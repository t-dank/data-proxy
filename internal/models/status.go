package models

import "time"

// StatusReport is the status page data (GET /api/status).
type StatusReport struct {
	Overall   string           `json:"overall"` // ok | degraded
	StartedAt time.Time        `json:"started_at"`
	CheckedAt time.Time        `json:"checked_at"`
	Databases []DatabaseStatus `json:"databases"`
	Modules   []ModuleStatus   `json:"modules"`
	Clients   []ClientStatus   `json:"clients"`
}

type DatabaseStatus struct {
	Name      string   `json:"name"`
	Target    string   `json:"target"` // user@host:port/db, never the password
	Status    string   `json:"status"` // ok | error | unused
	Error     string   `json:"error,omitempty"`
	LatencyMs *int64   `json:"latency_ms,omitempty"`
	UsedBy    []string `json:"used_by"`
}

type ModuleStatus struct {
	Name      string   `json:"name"`
	Databases []string `json:"databases"`
	Status    string   `json:"status"` // ok | db_down | off
	Reason    string   `json:"reason,omitempty"`
	Routes    []string `json:"routes"` // "METHOD /v1/<module>/path"
	Clients   []string `json:"clients"`
}

type ClientStatus struct {
	Name     string     `json:"name"`
	Modules  []string   `json:"modules"`
	Status   string     `json:"status"` // active | disabled | expired
	Limits   string     `json:"limits"`
	LastSeen *time.Time `json:"last_seen"`
	Requests int64      `json:"requests"`
	Denied   int64      `json:"denied"`
	Keys     []KeyInfo  `json:"keys"`
}
