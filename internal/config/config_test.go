package config

import "testing"

const admin = "admin: {listen: ':9090', state_dir: /tmp/x}\n"

func TestParseErrors(t *testing.T) {
	bad := map[string]string{
		"no clients":           admin + "server: {listen: ':1'}",
		"unknown field":        admin + "clients: {app: {key_sha256: abc}}",
		"half TLS":             admin + "server: {tls: {cert_file: a}}\nclients: {app: {}}",
		"no admin section":     "clients: {app: {}}",
		"admin without listen": "admin: {state_dir: /tmp/x}\nclients: {app: {}}",
		"bad admin ip":         "admin: {listen: ':0', state_dir: /tmp/x, allow_ips: [nope]}\nclients: {app: {}}",
	}
	for name, yml := range bad {
		if _, err := Parse([]byte(yml)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestDefaults(t *testing.T) {
	t.Setenv("DP_TEST_HOST", "db.local")
	c, err := Parse([]byte(admin + "databases: {main: {url: 'postgres://${DP_TEST_HOST}/x'}}\nclients: {app: {}}"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Listen != ":8080" || c.Databases["main"].MaxConns != 5 {
		t.Errorf("defaults: %+v", c)
	}
	if c.Databases["main"].URL != "postgres://db.local/x" {
		t.Errorf("env not expanded: %s", c.Databases["main"].URL)
	}
}

func TestStateDirDefault(t *testing.T) {
	c, err := Parse([]byte("admin: {listen: ':9090'}\nclients: {app: {}}"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Admin.StateDir != DefaultStateDir {
		t.Errorf("state_dir: got %q, want %q", c.Admin.StateDir, DefaultStateDir)
	}
}
