package repositories

import (
	"data-proxy/internal/models"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const AdminFile = "admin.json"

type adminRecord struct {
	User      string    `json:"user"`
	SHA256    string    `json:"sha256"`
	ChangedAt time.Time `json:"changed_at"`
}

// AdminStore re-reads admin.json when reset-admin replaces it, so no restart is needed.
type AdminStore struct {
	path string

	mu    sync.Mutex
	seen  os.FileInfo // admin.json as last read; nil if missing
	bad   bool        // admin.json exists but is damaged
	login models.AdminLogin
}

func NewAdminStore(stateDir string) *AdminStore {
	return &AdminStore{path: filepath.Join(stateDir, AdminFile)}
}

// Get returns found=false when there is no file. A damaged file is an error,
// so nobody gets in until it is fixed.
func (s *AdminStore) Get() (login models.AdminLogin, found bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := os.Stat(s.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		s.seen, s.bad = nil, false
		return login, false, nil
	case err != nil:
		return login, false, fmt.Errorf("read %s: %w", s.path, err)
	}
	if s.seen == nil || !os.SameFile(s.seen, st) || !st.ModTime().Equal(s.seen.ModTime()) || st.Size() != s.seen.Size() {
		l, readErr := readAdmin(s.path)
		s.seen, s.bad, s.login = st, readErr != nil, l
	}
	if s.bad {
		return login, false, fmt.Errorf("%s is damaged; run `data-proxy reset-admin` again", s.path)
	}
	return s.login, true, nil
}

func readAdmin(path string) (models.AdminLogin, error) {
	var l models.AdminLogin
	raw, err := os.ReadFile(path)
	if err != nil {
		return l, err
	}
	var rec adminRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return l, err
	}
	b, err := hex.DecodeString(rec.SHA256)
	if err != nil || len(b) != 32 || rec.User == "" {
		return l, errors.New("bad user or sha256")
	}
	l.User = rec.User
	copy(l.Hash[:], b)
	return l, nil
}

// Write saves the login with a password hash (hex).
func WriteAdmin(stateDir, user, sha256Hex string) error {
	data, err := json.MarshalIndent(adminRecord{User: user, SHA256: sha256Hex, ChangedAt: time.Now().UTC()}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(stateDir, AdminFile), data, true); err != nil {
		return fmt.Errorf("save admin login: %w", err)
	}
	return nil
}
