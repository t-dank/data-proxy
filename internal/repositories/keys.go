// Package repositories saves state files: client key hashes (keys.json) and the
// admin login (admin.json), both in admin.state_dir.
package repositories

import (
	"data-proxy/internal/models"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

const KeysFile = "keys.json"

var (
	ErrKeyNotFound = errors.New("key not found")
	ErrTooManyKeys = errors.New("too many keys")
)

// KeyStore keeps the keys in memory and writes the file on every change.
type KeyStore struct {
	mu     sync.RWMutex
	path   string
	list   []*models.Key
	byHash map[[32]byte]*models.Key
}

// Open loads <dir>/keys.json. A damaged file stops startup rather than
// silently dropping keys.
func OpenKeyStore(dir string) (*KeyStore, error) {
	s := &KeyStore{byHash: map[[32]byte]*models.Key{}}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("admin.state_dir: %w", err)
	}
	s.path = filepath.Join(dir, KeysFile)
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	var file struct {
		Keys []*models.Key `json:"keys"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("%s is damaged (%v); fix or remove it", s.path, err)
	}
	for _, k := range file.Keys {
		b, err := hex.DecodeString(k.SHA256)
		if err != nil || len(b) != 32 || k.ID == "" || k.Client == "" {
			return nil, fmt.Errorf("%s has a bad entry %q; fix or remove it", s.path, k.ID)
		}
		copy(k.Hash[:], b)
		s.list = append(s.list, k)
		s.byHash[k.Hash] = k
	}
	return s, nil
}

func (s *KeyStore) Lookup(sum [32]byte) *models.Key {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byHash[sum]
}

// ForClient returns the client's keys, oldest first.
func (s *KeyStore) ForClient(client string) []*models.Key {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*models.Key
	for _, k := range s.list {
		if k.Client == client {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *KeyStore) Add(r *models.Key, max int) error {
	b, err := hex.DecodeString(r.SHA256)
	if err != nil || len(b) != 32 {
		return errors.New("bad key hash")
	}
	copy(r.Hash[:], b)

	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, x := range s.list {
		if x.Client == r.Client {
			n++
		}
	}
	if n >= max {
		return fmt.Errorf("%w: client %s already has %d keys; revoke one first", ErrTooManyKeys, r.Client, n)
	}
	s.list = append(s.list, r)
	if err := s.saveLocked(); err != nil {
		s.list = s.list[:len(s.list)-1]
		return err
	}
	s.byHash[r.Hash] = r
	return nil
}

func (s *KeyStore) Remove(client, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, k := range s.list {
		if k.Client == client && k.ID == id {
			old := s.list
			s.list = append(append([]*models.Key{}, s.list[:i]...), s.list[i+1:]...)
			if err := s.saveLocked(); err != nil {
				s.list = old
				return err
			}
			delete(s.byHash, k.Hash)
			return nil
		}
	}
	return ErrKeyNotFound
}

func (s *KeyStore) saveLocked() error {
	data, err := json.MarshalIndent(struct {
		Keys []*models.Key `json:"keys"`
	}{s.list}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(s.path, data, false); err != nil {
		return fmt.Errorf("save keys: %w", err)
	}
	return nil
}
