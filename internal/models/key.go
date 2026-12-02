// Package models has the entities shared by the layers.
package models

import (
	"sync/atomic"
	"time"
)

// Key is one saved client API key. Only its hash is saved, never the key.
type Key struct {
	ID        string    `json:"id"`
	Client    string    `json:"client"`
	SHA256    string    `json:"sha256"`
	Label     string    `json:"label,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by_ip,omitempty"`

	Hash     [32]byte     `json:"-"`
	lastUsed atomic.Int64 // unix nanoseconds; in memory only
}

func (r *Key) Touch(t time.Time) { r.lastUsed.Store(t.UnixNano()) }

// LastUsed is kept in memory only, so it resets on restart.
func (r *Key) LastUsed() *time.Time {
	ns := r.lastUsed.Load()
	if ns == 0 {
		return nil
	}
	t := time.Unix(0, ns)
	return &t
}

// KeyInfo describes a key for the status page, without the key itself.
type KeyInfo struct {
	ID        string     `json:"id"`
	Label     string     `json:"label,omitempty"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
	LastUsed  *time.Time `json:"last_used"`
}

// CreatedKey is a new key. Key is shown once and never saved.
type CreatedKey struct {
	Client    string    `json:"client"`
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
	Key       string    `json:"key"`
}
