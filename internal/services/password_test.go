package services

import (
	"os"
	"path/filepath"
	"testing"

	"data-proxy/internal/repositories"
)

func newPassword(t *testing.T) (*Password, string) {
	dir := t.TempDir()
	return NewPassword(repositories.NewAdminStore(dir)), dir
}

func TestNobodyGetsInBeforeReset(t *testing.T) {
	pw, _ := newPassword(t)
	if pw.Configured() {
		t.Error("no password should be set yet")
	}
	if ok, _ := pw.Check("admin", ""); ok {
		t.Error("an empty password must not work")
	}
}

func TestResetAdmin(t *testing.T) {
	pw, dir := newPassword(t)

	user, pass, err := ResetAdmin(dir, "")

	if err != nil || user != DefaultAdminUser {
		t.Fatalf("reset: %s %v", user, err)
	}
	cases := []struct {
		name, user, pass string
		ok               bool
	}{
		{"right login", "admin", pass, true},
		{"wrong password", "admin", "wrong", false},
		{"wrong user", "someone", pass, false},
	}
	for _, c := range cases {
		if ok, _ := pw.Check(c.user, c.pass); ok != c.ok {
			t.Errorf("%s: got %v, want %v", c.name, ok, c.ok)
		}
	}
}

func TestResetAdminWithUser(t *testing.T) {
	pw, dir := newPassword(t)

	_, pass, _ := ResetAdmin(dir, "timofey")
	if ok, _ := pw.Check("timofey", pass); !ok {
		t.Error("new login does not work")
	}

	user, pass, _ := ResetAdmin(dir, "")
	if ok, _ := pw.Check("timofey", pass); user != "timofey" || !ok {
		t.Error("a reset without a user must keep the current login")
	}
}

func TestResetAdminErrors(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := ResetAdmin(dir, "bad name!"); err == nil {
		t.Error("a bad user name must be refused")
	}
	if _, _, err := ResetAdmin(filepath.Join(dir, "missing"), ""); err == nil {
		t.Error("a missing state_dir must be an error")
	}
}

func TestDamagedAdminFileLocksEveryoneOut(t *testing.T) {
	pw, dir := newPassword(t)
	_, pass, _ := ResetAdmin(dir, "")
	_ = os.WriteFile(filepath.Join(dir, repositories.AdminFile), []byte("{"), 0o600)

	if ok, err := pw.Check("admin", pass); ok || err == nil {
		t.Error("a damaged admin.json must refuse every password")
	}
}
