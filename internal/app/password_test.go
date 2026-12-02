package app

import (
	"testing"

	"data-proxy/internal/moduleapi"
	"data-proxy/internal/services"
)

// reset-admin works on a running proxy: no restart, the old password stops
// working, and client keys are not touched.
func TestResetAdminOnRunningProxy(t *testing.T) {
	p := newProxy(t, setup{clients: "{app: {}}", access: moduleapi.Access{"app": {"alpha"}}, keys: []string{"app"}})
	oldPass := p.adminPass

	user, newPass, err := services.ResetAdmin(p.stateDir, "")
	if err != nil || user != "admin" {
		t.Fatalf("reset: %s %v", user, err)
	}
	if p.login("admin", newPass) != 200 || p.login("admin", oldPass) != 401 {
		t.Error("new password must work and the old one must not")
	}
	expect(t, "client key still works", p.call("/v1/alpha/ping", p.keys["app"]), 200, "")
}
