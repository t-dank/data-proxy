package app

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"data-proxy/internal/moduleapi"
	"data-proxy/internal/services"
)

// Two clients: mobile starts with a key, app gets its keys in the tests.
func keysSetup(stateDir string) setup {
	return setup{
		clients:  "{app: {}, mobile: {}}",
		access:   moduleapi.Access{"app": {"alpha"}, "mobile": {"beta"}},
		keys:     []string{"mobile"},
		stateDir: stateDir,
	}
}

type createdKey struct{ ID, Key, Label string }

func createKey(t *testing.T, p *testProxy, client, body string) createdKey {
	t.Helper()
	rec := p.adminCall("POST", "/api/clients/"+client+"/keys", body)
	if rec.Code != 201 {
		t.Fatalf("create key: %d %s", rec.Code, rec.Body)
	}
	var k createdKey
	if err := json.Unmarshal(rec.Body.Bytes(), &k); err != nil {
		t.Fatal(err)
	}
	return k
}

// The whole life of a key: created on the status page, used on the API at
// once, kept after a restart, revoked, and refused at once.
func TestKeyLifecycle(t *testing.T) {
	dir := t.TempDir()
	p := newProxy(t, keysSetup(dir))

	k := createKey(t, p, "app", `{"label":"production"}`)
	if !strings.HasPrefix(k.Key, services.KeyPrefix) || k.Label != "production" {
		t.Fatalf("bad key: %+v", k)
	}

	expect(t, "new key works at once", p.call("/v1/alpha/ping", k.Key), 200, `"client":"app"`)
	expect(t, "only for app's modules", p.call("/v1/beta/ping", k.Key), 403, "")
	expect(t, "ping names the key", p.call("/v1/ping", k.Key), 200, `"key_id":"`+k.ID+`"`)
	expect(t, "other client's key still works", p.call("/v1/beta/ping", p.keys["mobile"]), 200, "")

	list := p.adminCall("GET", "/api/clients/app/keys", "")
	expect(t, "list shows the key id", list, 200, k.ID)
	if strings.Contains(list.Body.String(), k.Key) || strings.Contains(list.Body.String(), `"last_used":null`) {
		t.Errorf("list must hide the key and show last use: %s", list.Body)
	}

	restarted := newProxy(t, setup{clients: "{app: {}, mobile: {}}", access: keysSetup(dir).access, stateDir: dir})
	expect(t, "key survives a restart", restarted.call("/v1/alpha/ping", k.Key), 200, "")

	expect(t, "revoke", restarted.adminCall("DELETE", "/api/clients/app/keys/"+k.ID, ""), 204, "")
	expect(t, "revoked key is refused at once", restarted.call("/v1/alpha/ping", k.Key), 401, "")
	expect(t, "revoke twice", restarted.adminCall("DELETE", "/api/clients/app/keys/"+k.ID, ""), 404, "")
}

func TestKeyEndpointsAreProtected(t *testing.T) {
	p := newProxy(t, keysSetup(t.TempDir()))
	request := func(method, path string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.SetBasicAuth("admin", p.adminPass)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return p.serveAdmin(req)
	}
	page := map[string]string{"X-Requested-By": "data-proxy"}

	expect(t, "without X-Requested-By", request("POST", "/api/clients/app/keys", nil), 403, "X-Requested-By")
	expect(t, "revoke without X-Requested-By", request("DELETE", "/api/clients/app/keys/k_1", nil), 403, "")
	expect(t, "unknown client", request("POST", "/api/clients/nobody/keys", page), 404, "")
	expect(t, "not on the API port", p.call("/api/clients/app/keys", p.keys["mobile"]), 404, "")
}
