package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"data-proxy/internal/models"
	"data-proxy/internal/moduleapi"
)

func TestStatusPageLogin(t *testing.T) {
	p := newProxy(t, setup{clients: "{app: {}}", access: moduleapi.Access{"app": {"alpha"}}, keys: []string{"app"}})
	cases := []struct {
		name, user, pass string
		code             int
	}{
		{"no password", "", "", 401},
		{"client key is not the admin password", "admin", p.keys["app"], 401},
		{"right login", "admin", p.adminPass, 200},
	}
	for _, c := range cases {
		if code := p.login(c.user, c.pass); code != c.code {
			t.Errorf("%s: got %d, want %d", c.name, code, c.code)
		}
	}
}

func TestStatusPageFiles(t *testing.T) {
	p := newProxy(t, setup{clients: "{app: {}}", access: moduleapi.Access{"app": {"alpha"}}})
	rec := p.adminCall("GET", "/", "")
	expect(t, "page", rec, 200, "data-proxy")
	if rec.Header().Get("Content-Security-Policy") == "" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("missing security headers")
	}
	for _, f := range []string{"/app.js", "/style.css"} {
		expect(t, f, p.adminCall("GET", f, ""), 200, "")
	}
}

func TestStatusReport(t *testing.T) {
	p := newProxy(t, setup{
		clients: "{app: {}, old: {expires: 2020-01-01}}",
		extra: `databases:
  main:   {url: "postgres://reader:secret@127.0.0.1:1/main"}
  unused: {url: "postgres://x@127.0.0.1:1/unused"}`,
		modules: map[string]moduleapi.Entry{
			"alpha": {Module: &fakeModule{}, Databases: []string{"main"}},
			"beta":  {Module: &fakeModule{initErr: errors.New("boom")}},
		},
		access: moduleapi.Access{"app": {"alpha", "beta"}, "old": {"alpha"}},
		keys:   []string{"app"},
	})
	p.call("/v1/alpha/ping", p.keys["app"]) // one request, for the counters

	rec := p.adminCall("GET", "/api/status", "")
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatal("status must never show database passwords")
	}
	var s models.StatusReport
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}

	if s.Overall != "degraded" {
		t.Errorf("overall: %s", s.Overall)
	}
	db := map[string]models.DatabaseStatus{}
	for _, d := range s.Databases {
		db[d.Name] = d
	}
	if db["main"].Status != "error" || db["main"].Target != "reader@127.0.0.1:1/main" || db["unused"].Status != "unused" {
		t.Errorf("databases: %+v", s.Databases)
	}
	mod := map[string]models.ModuleStatus{}
	for _, m := range s.Modules {
		mod[m.Name] = m
	}
	if mod["alpha"].Status != "db_down" || mod["beta"].Status != "off" || !strings.Contains(mod["beta"].Reason, "boom") {
		t.Errorf("modules: %+v", s.Modules)
	}
	cl := map[string]models.ClientStatus{}
	for _, c := range s.Clients {
		cl[c.Name] = c
	}
	if c := cl["app"]; c.Requests != 1 || c.LastSeen == nil || c.Status != "active" || len(c.Keys) != 1 {
		t.Errorf("app: %+v", c)
	}
	if cl["old"].Status != "expired" {
		t.Errorf("old: %+v", cl["old"])
	}
}
