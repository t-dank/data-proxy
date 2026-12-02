package repositories

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"data-proxy/internal/models"
)

func newRecord(id, client, key string) (*models.Key, [32]byte) {
	sum := sha256.Sum256([]byte(key))
	return &models.Key{ID: id, Client: client, SHA256: hex.EncodeToString(sum[:]), CreatedAt: time.Now()}, sum
}

func TestKeyStoreSavesAndLoads(t *testing.T) {
	dir := t.TempDir()
	store, _ := OpenKeyStore(dir)
	rec, sum := newRecord("k_1", "app", "dp_secret")
	if err := store.Add(rec, 10); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenKeyStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if k := reopened.Lookup(sum); k == nil || k.ID != "k_1" || k.Client != "app" {
		t.Errorf("key not found after reopening: %+v", k)
	}
	if list := reopened.ForClient("app"); len(list) != 1 {
		t.Errorf("want 1 key for app, got %d", len(list))
	}
}

func TestKeyStoreFileIsPrivateAndHasNoKeys(t *testing.T) {
	dir := t.TempDir()
	store, _ := OpenKeyStore(dir)
	rec, _ := newRecord("k_1", "app", "dp_secret")
	_ = store.Add(rec, 10)

	path := filepath.Join(dir, KeysFile)
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "dp_secret") {
		t.Error("the file must never hold the key itself")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestKeyStoreRemove(t *testing.T) {
	dir := t.TempDir()
	store, _ := OpenKeyStore(dir)
	rec, sum := newRecord("k_1", "app", "dp_secret")
	_ = store.Add(rec, 10)

	if err := store.Remove("app", "k_1"); err != nil {
		t.Fatal(err)
	}
	if store.Lookup(sum) != nil {
		t.Error("removed key still found")
	}
	if reopened, _ := OpenKeyStore(dir); reopened.Lookup(sum) != nil {
		t.Error("removed key came back after reopening")
	}
	if err := store.Remove("app", "k_1"); !errors.Is(err, ErrKeyNotFound) {
		t.Errorf("removing twice: want ErrKeyNotFound, got %v", err)
	}
}

func TestKeyStoreRemoveOnlyOwnKeys(t *testing.T) {
	store, _ := OpenKeyStore(t.TempDir())
	rec, sum := newRecord("k_1", "app", "dp_secret")
	_ = store.Add(rec, 10)

	if err := store.Remove("other", "k_1"); !errors.Is(err, ErrKeyNotFound) {
		t.Errorf("another client removed app's key: %v", err)
	}
	if store.Lookup(sum) == nil {
		t.Error("key is gone")
	}
}

func TestKeyStoreLimitPerClient(t *testing.T) {
	store, _ := OpenKeyStore(t.TempDir())
	for _, id := range []string{"k_a", "k_b"} {
		rec, _ := newRecord(id, "app", "dp_"+id)
		if err := store.Add(rec, 2); err != nil {
			t.Fatal(err)
		}
	}
	rec, _ := newRecord("k_c", "app", "dp_k_c")
	if err := store.Add(rec, 2); !errors.Is(err, ErrTooManyKeys) {
		t.Errorf("want ErrTooManyKeys, got %v", err)
	}
	other, _ := newRecord("k_d", "other", "dp_k_d")
	if err := store.Add(other, 2); err != nil {
		t.Errorf("the limit is per client: %v", err)
	}
}

func TestKeyStoreRefusesDamagedFile(t *testing.T) {
	cases := map[string]string{
		"not JSON":  "{not json",
		"bad entry": `{"keys":[{"id":"","client":"app","sha256":"abc"}]}`,
	}
	for name, content := range cases {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, KeysFile), []byte(content), 0o600)
		if _, err := OpenKeyStore(dir); err == nil {
			t.Errorf("%s: a damaged file must stop startup", name)
		}
	}
}
