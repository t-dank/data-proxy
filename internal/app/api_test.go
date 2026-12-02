package app

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"data-proxy/internal/moduleapi"
)

// Two clients: app, and ip which may only call from 10.0.0.0/8.
var limitedClients = setup{
	clients: "{app: {}, ip: {allow_ips: [10.0.0.0/8]}}",
	access:  moduleapi.Access{"app": {"alpha"}, "ip": {"alpha"}},
	keys:    []string{"app", "ip"},
}

func TestAccess(t *testing.T) {
	p := newProxy(t, limitedClients)
	k := p.keys
	cases := []struct {
		name, path, key string
		code            int
		body            string
	}{
		{"no key", "/v1/alpha/ping", "", 401, "unauthorized"},
		{"allowed module", "/v1/alpha/ping", k["app"], 200, `"client":"app"`},
		{"other module", "/v1/beta/ping", k["app"], 403, "forbidden"},
		{"modules list", "/v1/modules", k["app"], 200, `{"client":"app","modules":["alpha"],"unavailable":[]}`},
		{"ping", "/v1/ping", k["app"], 200, `{"client":"app","key_id":"k_app","status":"ok",`},
		{"ping needs a key", "/v1/ping", "", 401, "unauthorized"},
		{"health is public", "/healthz", "", 200, `"status"`},
	}
	for _, c := range cases {
		expect(t, c.name, p.call(c.path, c.key), c.code, c.body)
	}
}

func TestIPAllowList(t *testing.T) {
	p := newProxy(t, limitedClients)
	from := func(ip, forwardedFor string) int {
		req := httptest.NewRequest("GET", "/v1/alpha/ping", nil)
		req.RemoteAddr = ip + ":5555"
		req.Header.Set("Authorization", "Bearer "+p.keys["ip"])
		req.Header.Set("X-Forwarded-For", forwardedFor)
		rec := httptest.NewRecorder()
		p.API.ServeHTTP(rec, req)
		return rec.Code
	}
	if c := from("10.1.2.3", ""); c != 200 {
		t.Errorf("allowed IP: %d", c)
	}
	if c := from("192.0.2.1", "10.1.2.3"); c != 403 {
		t.Errorf("a faked X-Forwarded-For must not help: %d", c)
	}
}

func TestStartupErrors(t *testing.T) {
	appOnly := moduleapi.Access{"app": {"alpha"}}
	cases := []struct {
		name    string
		s       setup
		wantErr string
	}{
		{"module typo in access", setup{clients: "{app: {}}", access: moduleapi.Access{"app": {"alpah"}}}, `module "alpah" does not exist (available: alpha, beta)`},
		{"empty module list", setup{clients: "{app: {}}", access: appOnly, modules: map[string]moduleapi.Entry{}}, "module list is empty"},
		{"bad module name", setup{clients: "{app: {}}", access: appOnly, modules: map[string]moduleapi.Entry{"Bad Name": {Module: &fakeModule{}}}}, "invalid module name"},
	}
	for _, c := range cases {
		_, err := buildProxy(t, c.s)
		if err == nil || !strings.Contains(err.Error(), c.wantErr) {
			t.Errorf("%s: want error containing %q, got %v", c.name, c.wantErr, err)
		}
	}
}

func TestUnreachableDatabaseAtStartupIsNotFatal(t *testing.T) {
	mods := map[string]moduleapi.Entry{"alpha": {Module: &fakeModule{validate: errors.New("db down")}}}
	if _, err := buildProxy(t, setup{clients: "{app: {}}", access: moduleapi.Access{"app": {"alpha"}}, modules: mods}); err != nil {
		t.Errorf("startup should continue: %v", err)
	}
}

func TestBrokenModulesAreSwitchedOff(t *testing.T) {
	ok := &fakeModule{}
	p := newProxy(t, setup{
		clients: "{app: {}}",
		extra: `databases:
  good:  {url: "postgres://x@127.0.0.1:1/good"}
  other: {url: "postgres://x@127.0.0.1:1/other"}
  empty: {url: "${NOPE_NOT_SET}"}`,
		modules: map[string]moduleapi.Entry{
			"alpha":   {Module: ok, Databases: []string{"good"}},
			"typo":    {Module: &fakeModule{}, Databases: []string{"godo"}},
			"nodb":    {Module: &fakeModule{}, Databases: []string{"empty"}},
			"initerr": {Module: &fakeModule{initErr: errors.New("boom")}},
			"badsql":  {Module: &fakeModule{validate: &pgconn.PgError{Code: "42703", Message: "column does not exist"}}},
		},
		access: moduleapi.Access{"app": {"alpha", "typo", "nodb", "initerr", "badsql"}},
		keys:   []string{"app"},
	})
	key := p.keys["app"]

	expect(t, "working module", p.call("/v1/alpha/ping", key), 200, "")
	for _, m := range []string{"typo", "nodb", "initerr", "badsql"} {
		expect(t, m, p.call("/v1/"+m+"/ping", key), 503, "module unavailable")
	}
	expect(t, "switched-off module still needs a key", p.call("/v1/typo/ping", ""), 401, "")
	expect(t, "modules list", p.call("/v1/modules", key), 200, `"modules":["alpha"],"unavailable":["badsql","initerr","nodb","typo"]`)
	expect(t, "health", p.call("/healthz", ""), 200, "degraded")

	if db, err := ok.deps.DB(); err != nil || db == nil {
		t.Errorf("module did not get its database: %v", err)
	}
	if _, err := ok.deps.DBNamed("other"); err == nil {
		t.Error("module reached a database it did not list")
	}
}
