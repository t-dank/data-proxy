package repositories

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func hashHex(pass string) string {
	sum := sha256.Sum256([]byte(pass))
	return hex.EncodeToString(sum[:])
}

func TestAdminStoreWithoutFile(t *testing.T) {
	_, found, err := NewAdminStore(t.TempDir()).Get()
	if found || err != nil {
		t.Errorf("no admin.json: want not found and no error, got %v %v", found, err)
	}
}

func TestAdminStoreSavesLogin(t *testing.T) {
	dir := t.TempDir()
	if err := WriteAdmin(dir, "timofey", hashHex("pass1")); err != nil {
		t.Fatal(err)
	}

	login, found, err := NewAdminStore(dir).Get()
	if err != nil || !found || login.User != "timofey" || login.Hash != sha256.Sum256([]byte("pass1")) {
		t.Errorf("got %+v %v %v", login, found, err)
	}
	if fi, _ := os.Stat(filepath.Join(dir, AdminFile)); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", fi.Mode().Perm())
	}
}

// reset-admin replaces the file while the proxy runs; the store must see it.
func TestAdminStoreSeesReplacedFile(t *testing.T) {
	dir := t.TempDir()
	store := NewAdminStore(dir)
	_ = WriteAdmin(dir, "admin", hashHex("old"))
	_, _, _ = store.Get()

	_ = WriteAdmin(dir, "admin", hashHex("new"))
	login, _, _ := store.Get()
	if login.Hash != sha256.Sum256([]byte("new")) {
		t.Error("store still returns the old password")
	}
}

func TestAdminStoreRefusesDamagedFile(t *testing.T) {
	cases := map[string]string{
		"not JSON": "{",
		"no user":  `{"user":"","sha256":"` + hashHex("x") + `"}`,
		"bad hash": `{"user":"admin","sha256":"abc"}`,
	}
	for name, content := range cases {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, AdminFile), []byte(content), 0o600)
		if _, _, err := NewAdminStore(dir).Get(); err == nil {
			t.Errorf("%s: a damaged admin.json must be an error", name)
		}
	}
}
