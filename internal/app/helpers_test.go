package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"data-proxy/internal/config"
	"data-proxy/internal/models"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/repositories"
	"data-proxy/internal/services"
)

// setup describes the proxy a test needs.
type setup struct {
	clients  string                     // the clients: section of config.yaml
	extra    string                     // more config.yaml, e.g. databases:
	admin    string                     // more admin: settings, e.g. "allow_ips: [10.0.0.0/8]"
	stateDir string                     // reuse a folder (restart); default: new temp folder
	modules  map[string]moduleapi.Entry // default: alpha and beta
	access   moduleapi.Access
	keys     []string // clients that get an API key
}

// testProxy is a running proxy plus what a test needs to call it.
type testProxy struct {
	*App
	stateDir  string
	adminPass string
	keys      map[string]string // client -> API key
}

// newProxy builds the proxy and fails the test if it cannot start.
func newProxy(t *testing.T, s setup) *testProxy {
	t.Helper()
	p, err := buildProxy(t, s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// buildProxy builds the proxy the way `data-proxy` does: config, then an admin
// login (as reset-admin saves it), then keys (as the status page saves them).
func buildProxy(t *testing.T, s setup) (*testProxy, error) {
	t.Helper()
	if s.stateDir == "" {
		s.stateDir = t.TempDir()
	}
	if s.modules == nil {
		s.modules = map[string]moduleapi.Entry{"alpha": {Module: &fakeModule{}}, "beta": {Module: &fakeModule{}}}
	}
	yml := "admin: {listen: ':0', state_dir: '" + s.stateDir + "'"
	if s.admin != "" {
		yml += ", " + s.admin
	}
	yml += "}\nclients: " + s.clients + "\n" + s.extra
	cfg, err := config.Parse([]byte(yml))
	if err != nil {
		return nil, err
	}

	p := &testProxy{stateDir: s.stateDir, adminPass: newKey(t), keys: map[string]string{}}
	if err := repositories.WriteAdmin(s.stateDir, "admin", services.HashKey(p.adminPass)); err != nil {
		t.Fatal(err)
	}
	store, err := repositories.OpenKeyStore(s.stateDir)
	if err != nil {
		return nil, err
	}
	for _, client := range s.keys {
		key := newKey(t)
		rec := &models.Key{ID: "k_" + client, Client: client, SHA256: services.HashKey(key), CreatedAt: time.Now()}
		if err := store.Add(rec, services.MaxKeysPerClient); err != nil {
			t.Fatal(err)
		}
		p.keys[client] = key
	}

	p.App, err = Build(context.Background(), cfg, s.modules, s.access, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		return nil, err
	}
	t.Cleanup(p.Close)
	return p, nil
}

func newKey(t *testing.T) string {
	k, _, err := services.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// call sends GET path to the API port with an API key ("" = none).
func (p *testProxy) call(path, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil) // from 192.0.2.1
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	p.API.ServeHTTP(rec, req)
	return rec
}

// adminCall sends a request to the status page port, logged in as admin,
// the way the page itself does (with X-Requested-By).
func (p *testProxy) adminCall(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.SetBasicAuth("admin", p.adminPass)
	req.Header.Set("X-Requested-By", "data-proxy")
	return p.serveAdmin(req)
}

func (p *testProxy) serveAdmin(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	p.Admin.ServeHTTP(rec, req)
	return rec
}

// login tries the status page with a user name and password.
func (p *testProxy) login(user, pass string) int {
	req := httptest.NewRequest("GET", "/api/status", nil)
	req.SetBasicAuth(user, pass)
	return p.serveAdmin(req).Code
}

// fakeModule answers GET /v1/<name>/ping with the calling client's name.
type fakeModule struct {
	validate error
	initErr  error
	deps     moduleapi.Deps
}

func (f *fakeModule) Init(d moduleapi.Deps) error    { f.deps = d; return f.initErr }
func (f *fakeModule) Validate(context.Context) error { return f.validate }
func (f *fakeModule) Routes(r moduleapi.Router) {
	r.Handle("GET", "/ping", func(w http.ResponseWriter, r *http.Request) {
		moduleapi.JSON(w, 200, map[string]string{"client": moduleapi.CallerFrom(r.Context()).Client})
	})
}

// expect fails the test if rec does not have code and a body containing body.
func expect(t *testing.T, name string, rec *httptest.ResponseRecorder, code int, body string) {
	t.Helper()
	if rec.Code != code || !strings.Contains(rec.Body.String(), body) {
		t.Errorf("%s: got %d %s, want %d containing %q", name, rec.Code, strings.TrimSpace(rec.Body.String()), code, body)
	}
}
