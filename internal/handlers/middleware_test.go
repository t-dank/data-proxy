package handlers

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"data-proxy/internal/config"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/netutil"
	"data-proxy/internal/repositories"
	"data-proxy/internal/services"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// ok answers 200 with the caller's client name.
var ok = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, moduleapi.CallerFrom(r.Context()).Client)
})

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// newAuth returns the auth service and a valid key for client "app"
// (module alpha, rate limit of 1 request).
func newAuth(t *testing.T) (*services.Auth, string) {
	t.Helper()
	cfg, err := config.Parse([]byte("admin: {listen: ':0', state_dir: /tmp/x}\nclients: {app: {rate_limit: {per_second: 0.001, burst: 1}}}"))
	if err != nil {
		t.Fatal(err)
	}
	store, _ := repositories.OpenKeyStore(t.TempDir())
	auth, err := services.NewAuth(cfg, []string{"alpha", "beta"}, moduleapi.Access{"app": {"alpha"}}, store, quiet)
	if err != nil {
		t.Fatal(err)
	}
	created, err := services.NewKeys(auth, store).Create("app", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return auth, created.Key
}

func withKey(key string) *http.Request {
	req := httptest.NewRequest("GET", "/", nil)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	return req
}

func TestRequireKey(t *testing.T) {
	auth, key := newAuth(t)
	alpha := RequireKey(auth, quiet, "alpha")(ok)
	beta := RequireKey(auth, quiet, "beta")(ok)

	if rec := serve(alpha, withKey("")); rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("no key: %d", rec.Code)
	}
	if rec := serve(beta, withKey(key)); rec.Code != 403 {
		t.Errorf("module not allowed: %d", rec.Code)
	}
	if rec := serve(alpha, withKey(key)); rec.Code != 200 || rec.Body.String() != "app" {
		t.Errorf("allowed: %d %q; the handler must see the caller", rec.Code, rec.Body)
	}
	if rec := serve(alpha, withKey(key)); rec.Code != 429 || rec.Header().Get("Retry-After") == "" {
		t.Errorf("over the rate limit: %d", rec.Code)
	}
}

// Refusals tell the caller nothing; the reason goes to the log only.
func TestRequireKeyHidesReason(t *testing.T) {
	auth, _ := newAuth(t)
	var logs bytes.Buffer
	h := RequireKey(auth, slog.New(slog.NewTextHandler(&logs, nil)), "alpha")(ok)

	rec := serve(h, withKey("dp_wrong"))

	if strings.Contains(rec.Body.String(), "unknown API key") {
		t.Error("the caller must not see the reason")
	}
	if !strings.Contains(logs.String(), "unknown API key") || strings.Contains(logs.String(), "dp_wrong") {
		t.Errorf("the log must have the reason but never the key: %s", logs.String())
	}
}

func TestAdminLogin(t *testing.T) {
	dir := t.TempDir()
	_, pass, _ := services.ResetAdmin(dir, "")
	pw := services.NewPassword(repositories.NewAdminStore(dir))
	allowLocal, _ := netutil.ParseAllowList([]string{"192.0.2.0/24"})
	h := AdminLogin(pw, allowLocal, quiet)(ok)

	login := func(user, pass, from string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = from + ":5555"
		req.SetBasicAuth(user, pass)
		return serve(h, req)
	}
	if rec := login("admin", pass, "192.0.2.1"); rec.Code != 200 {
		t.Errorf("right login: %d", rec.Code)
	}
	if rec := login("admin", "wrong", "192.0.2.1"); rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("wrong password: %d", rec.Code)
	}
	if rec := login("admin", pass, "10.0.0.1"); rec.Code != 403 {
		t.Errorf("IP not allowed: %d", rec.Code)
	}
}

func TestAdminLoginSlowsDownGuessing(t *testing.T) {
	dir := t.TempDir()
	_, _, _ = services.ResetAdmin(dir, "")
	h := AdminLogin(services.NewPassword(repositories.NewAdminStore(dir)), nil, quiet)(ok)

	codes := map[int]int{}
	for range 20 {
		req := httptest.NewRequest("GET", "/", nil)
		req.SetBasicAuth("admin", "guess")
		codes[serve(h, req).Code]++
	}
	if codes[429] == 0 {
		t.Errorf("20 fast wrong guesses must hit the limit: %v", codes)
	}
}

func TestSameOrigin(t *testing.T) {
	h := SameOrigin(ok)
	request := func(header, origin string) int {
		req := httptest.NewRequest("POST", "http://proxy.local/api", nil)
		if header != "" {
			req.Header.Set("X-Requested-By", header)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		return serve(h, req).Code
	}
	cases := []struct {
		name, header, origin string
		code                 int
	}{
		{"no header", "", "", 403},
		{"other site", "data-proxy", "https://evil.example", 403},
		{"same site", "data-proxy", "http://proxy.local", 200},
		{"no Origin (not a browser)", "data-proxy", "", 200},
	}
	for _, c := range cases {
		if code := request(c.header, c.origin); code != c.code {
			t.Errorf("%s: got %d, want %d", c.name, code, c.code)
		}
	}
}

func TestTimeout(t *testing.T) {
	var deadline time.Time
	h := Timeout(time.Second)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deadline, _ = r.Context().Deadline()
	}))
	serve(h, httptest.NewRequest("GET", "/", nil))
	if until := time.Until(deadline); until <= 0 || until > time.Second {
		t.Errorf("handler must get a 1s deadline, got %v", until)
	}
}

func TestSecurityHeaders(t *testing.T) {
	api := serve(NoCache(ok), httptest.NewRequest("GET", "/", nil)).Header()
	if api.Get("Cache-Control") != "no-store" || api.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("API headers: %v", api)
	}
	page := serve(PageHeaders(ok), httptest.NewRequest("GET", "/", nil)).Header()
	if page.Get("X-Frame-Options") != "DENY" || page.Get("Content-Security-Policy") == "" || page.Get("Cache-Control") != "no-store" {
		t.Errorf("page headers: %v", page)
	}
}

func TestLogRequests(t *testing.T) {
	auth, key := newAuth(t)
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	h := LogRequests(log)(RequireKey(auth, quiet, "alpha")(ok))

	serve(h, withKey(key))

	line := logs.String()
	for _, want := range []string{"msg=request", "client=app", "status=200", "path=/"} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q: %s", want, line)
		}
	}
	if strings.Contains(line, key) {
		t.Error("the key must never be logged")
	}
}
