package services

import (
	"io"
	"log/slog"
	"net/netip"
	"testing"

	"data-proxy/internal/config"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/repositories"
)

var anyIP = netip.MustParseAddr("192.0.2.1")

// newAuth builds the auth service for the clients in clientsYAML, with
// modules alpha and beta and an empty key store.
func newAuth(t *testing.T, clientsYAML string, access moduleapi.Access) (*Auth, *repositories.KeyStore) {
	t.Helper()
	cfg, err := config.Parse([]byte("admin: {listen: ':0', state_dir: /tmp/x}\nclients: " + clientsYAML))
	if err != nil {
		t.Fatal(err)
	}
	store, err := repositories.OpenKeyStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth, err := NewAuth(cfg, []string{"alpha", "beta"}, access, store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return auth, store
}

// newKeys returns the keys service for one client, "app", allowed to use alpha.
func newKeys(t *testing.T) (*Keys, *Auth) {
	t.Helper()
	auth, store := newAuth(t, "{app: {}}", moduleapi.Access{"app": {"alpha"}})
	return NewKeys(auth, store), auth
}
