package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"data-proxy/internal/models"
	"data-proxy/internal/repositories"
)

// MaxKeysPerClient allows rotation (old + new) without key sprawl.
const MaxKeysPerClient = 10

var (
	ErrNoClient    = errors.New("no such client in config.yaml")
	ErrKeyLabel    = errors.New("label is longer than 64 characters")
	ErrKeyNotFound = repositories.ErrKeyNotFound
	ErrTooManyKeys = repositories.ErrTooManyKeys
)

type Keys struct {
	auth  *Auth
	store *repositories.KeyStore
}

func NewKeys(a *Auth, store *repositories.KeyStore) *Keys { return &Keys{auth: a, store: store} }

func (s *Keys) check(client string) error {
	if s.auth.Client(client) == nil {
		return ErrNoClient
	}
	return nil
}

// List returns a client's keys, oldest first.
func (s *Keys) List(client string) ([]models.KeyInfo, error) {
	if err := s.check(client); err != nil {
		return nil, err
	}
	out := []models.KeyInfo{}
	for _, k := range s.store.ForClient(client) {
		t := k.CreatedAt
		out = append(out, models.KeyInfo{ID: k.ID, Label: k.Label, CreatedAt: &t, LastUsed: k.LastUsed()})
	}
	return out, nil
}

func (s *Keys) Create(client, label, ip string) (*models.CreatedKey, error) {
	if err := s.check(client); err != nil {
		return nil, err
	}
	label = strings.TrimSpace(label)
	if len(label) > 64 {
		return nil, ErrKeyLabel
	}
	key, hash, err := NewKey()
	if err != nil {
		return nil, err
	}
	idb := make([]byte, 4)
	if _, err := rand.Read(idb); err != nil {
		return nil, err
	}
	rec := &models.Key{ID: "k_" + hex.EncodeToString(idb), Client: client, SHA256: hash,
		Label: label, CreatedAt: time.Now().UTC().Truncate(time.Second), CreatedBy: ip}
	if err := s.store.Add(rec, MaxKeysPerClient); err != nil {
		return nil, err
	}
	return &models.CreatedKey{Client: client, ID: rec.ID, Label: rec.Label, CreatedAt: rec.CreatedAt, Key: key}, nil
}

func (s *Keys) Revoke(client, id string) error {
	if err := s.check(client); err != nil {
		return err
	}
	return s.store.Remove(client, id)
}
