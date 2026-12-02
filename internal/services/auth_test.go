package services

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"data-proxy/internal/config"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/repositories"
)

func TestNewKey(t *testing.T) {
	k, h, _ := NewKey()
	if !strings.HasPrefix(k, KeyPrefix) || len(k) < 40 || HashKey(k) != h || len(h) != 64 {
		t.Errorf("bad key/hash: %s %s", k, h)
	}
	if k2, _, _ := NewKey(); k == k2 {
		t.Error("keys must be random")
	}
}

func TestAccessReport(t *testing.T) {
	cfg, err := config.Parse([]byte(`
admin: {listen: ":0", state_dir: /tmp/x}
clients:
  app:   {}
  old:   {expires: 2020-01-01}
  off:   {disabled: true}
  ip:    {allow_ips: [10.0.0.0/8]}
`))
	if err != nil {
		t.Fatal(err)
	}
	mods := map[string]moduleapi.Entry{"alpha": {}, "beta": {}, "gamma": {Databases: []string{"mian"}}}
	access := moduleapi.Access{"app": {"alpha", "beta"}, "old": {"alpha"}, "off": {"alpha"}, "ip": {"alpha"}}
	got := AccessReport(cfg, mods, access)
	for _, want := range []string{
		"CLIENT", "app", "alpha, beta", "DISABLED", "expires 2020-01-01", "only from 10.0.0.0/8",
		"MODULE", "DATABASES", "app, ip, off, old", "(nobody)", `OFF: database "mian" is not in config.yaml`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
}

func TestAuthenticate(t *testing.T) {
	auth, store := newAuth(t, `
  app: {}
  off: {disabled: true}
  old: {expires: 2020-01-01}
  ip:  {allow_ips: [10.0.0.0/8]}`,
		moduleapi.Access{"app": {"alpha"}, "off": {"alpha"}, "old": {"alpha"}, "ip": {"alpha"}})
	keys := NewKeys(auth, store)
	key := func(client string) string {
		created, err := keys.Create(client, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return created.Key
	}
	cases := []struct {
		name   string
		key    string
		ip     string
		status int // 0 = accepted
	}{
		{"valid key", key("app"), "192.0.2.1", 0},
		{"no key", "", "192.0.2.1", http.StatusUnauthorized},
		{"unknown key", "dp_nope", "192.0.2.1", http.StatusUnauthorized},
		{"disabled client", key("off"), "192.0.2.1", http.StatusUnauthorized},
		{"expired client", key("old"), "192.0.2.1", http.StatusUnauthorized},
		{"wrong IP", key("ip"), "192.0.2.1", http.StatusForbidden},
		{"allowed IP", key("ip"), "10.1.2.3", 0},
	}
	app := key("app")
	for _, pasted := range []string{app + " ", " " + app, `"` + app + `"`, app + "\n"} {
		cases = append(cases, struct {
			name   string
			key    string
			ip     string
			status int
		}{"copy-pasted key " + strings.TrimSpace(pasted), pasted, "192.0.2.1", 0})
	}
	for _, c := range cases {
		_, _, err := auth.Authenticate(c.key, netip.MustParseAddr(c.ip))
		if got := deniedStatus(err); got != c.status {
			t.Errorf("%s: got status %d, want %d (%v)", c.name, got, c.status, err)
		}
	}
}

func TestAuthorize(t *testing.T) {
	auth, _ := newAuth(t, "{app: {rate_limit: {per_second: 0.001, burst: 1}}}", moduleapi.Access{"app": {"alpha"}})
	app := auth.Client("app")

	if got := deniedStatus(auth.Authorize(app, "beta")); got != http.StatusForbidden {
		t.Errorf("other module: got %d, want 403", got)
	}
	if got := deniedStatus(auth.Authorize(app, "alpha")); got != 0 {
		t.Errorf("own module: got %d, want accepted", got)
	}
	if got := deniedStatus(auth.Authorize(app, "alpha")); got != http.StatusTooManyRequests {
		t.Errorf("over the rate limit: got %d, want 429", got)
	}
}

func TestNewAuthRefusesMismatches(t *testing.T) {
	cfg, err := config.Parse([]byte("admin: {listen: ':0', state_dir: /tmp/x}\nclients: {app: {}}"))
	if err != nil {
		t.Fatal(err)
	}
	store, _ := repositories.OpenKeyStore(t.TempDir())
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cases := map[string]moduleapi.Access{
		"client without modules":   {},
		"unknown client in access": {"app": {"alpha"}, "aap": {"alpha"}},
		"unknown module":           {"app": {"alpah"}},
	}
	for name, access := range cases {
		if _, err := NewAuth(cfg, []string{"alpha"}, access, store, log); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

// deniedStatus is the HTTP status of a refusal, or 0 if err is nil.
func deniedStatus(err error) int {
	var d *Denied
	if errors.As(err, &d) {
		return d.Status
	}
	if err != nil {
		return -1
	}
	return 0
}
