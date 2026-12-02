// Status reports databases, modules and clients for the status page,
// /healthz and /v1/modules.
package services

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"data-proxy/internal/config"
	"data-proxy/internal/database"
	"data-proxy/internal/models"
	"data-proxy/internal/moduleapi"
)

type StatusState struct {
	Config   *config.Config
	Modules  map[string]moduleapi.Entry
	Pools    map[string]*pgxpool.Pool // open databases
	DBErrors map[string]error         // databases that could not be opened
	Broken   map[string]string        // switched-off modules and why
	Routes   map[string][]string      // module -> "METHOD /path"
	Started  time.Time
	Auth     *Auth
	Keys     *Keys
	Log      *slog.Logger
}

type Status struct{ st StatusState }

func NewStatus(st StatusState) *Status { return &Status{st: st} }

// Report pings every database now.
func (s *Status) Report(ctx context.Context) models.StatusReport {
	st := s.st
	now := time.Now()
	res := models.StatusReport{Overall: "ok", StartedAt: st.Started, CheckedAt: now}
	res.Databases = s.databases(ctx)

	users := map[string][]string{}
	res.Clients = []models.ClientStatus{}
	for _, name := range slices.Sorted(maps.Keys(st.Config.Clients)) {
		cc := st.Config.Clients[name]
		cs := models.ClientStatus{Name: name, Status: "active", Limits: cc.Limits(), Modules: []string{}, Keys: []models.KeyInfo{}}
		if list, err := st.Keys.List(name); err == nil {
			cs.Keys = list
		}
		if c := st.Auth.Client(name); c != nil {
			cs.Modules = c.Modules()
			for _, m := range cs.Modules {
				users[m] = append(users[m], name)
			}
			cs.Requests, cs.Denied, cs.LastSeen = c.Usage()
		}
		switch {
		case cc.Disabled:
			cs.Status = "disabled"
		case cc.Expires != nil && now.After(*cc.Expires):
			cs.Status = "expired"
		}
		res.Clients = append(res.Clients, cs)
	}

	dbDown := map[string]bool{}
	for _, d := range res.Databases {
		if d.Status == "error" {
			dbDown[d.Name] = true
			res.Overall = "degraded"
		}
	}
	res.Modules = []models.ModuleStatus{}
	for _, name := range moduleapi.Names(st.Modules) {
		ms := models.ModuleStatus{Name: name, Databases: orEmpty(st.Modules[name].Databases), Status: "ok",
			Clients: orEmpty(users[name]), Routes: orEmpty(st.Routes[name])}
		slices.Sort(ms.Clients)
		if why := st.Broken[name]; why != "" {
			ms.Status, ms.Reason = "off", why
			res.Overall = "degraded"
		} else {
			for _, db := range ms.Databases {
				if dbDown[db] {
					ms.Status, ms.Reason = "db_down", "database "+db+" is not connected; requests will fail until it is back"
					break
				}
			}
		}
		res.Modules = append(res.Modules, ms)
	}
	return res
}

func (s *Status) databases(ctx context.Context) []models.DatabaseStatus {
	st := s.st
	usedBy := map[string][]string{}
	for _, m := range moduleapi.Names(st.Modules) {
		for _, db := range st.Modules[m].Databases {
			usedBy[db] = append(usedBy[db], m)
		}
	}
	names := slices.Sorted(maps.Keys(st.Config.Databases))
	out := make([]models.DatabaseStatus, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		out[i] = models.DatabaseStatus{Name: name, Target: database.Target(st.Config.Databases[name].URL), UsedBy: orEmpty(usedBy[name])}
		pool, open := st.Pools[name]
		switch {
		case st.DBErrors[name] != nil:
			out[i].Status, out[i].Error = "error", st.DBErrors[name].Error()
		case !open:
			out[i].Status = "unused"
		default:
			wg.Go(func() {
				pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
				defer cancel()
				start := time.Now()
				if err := pool.Ping(pctx); err != nil {
					out[i].Status, out[i].Error = "error", err.Error()
					return
				}
				ms := time.Since(start).Milliseconds()
				out[i].Status, out[i].LatencyMs = "ok", &ms
			})
		}
	}
	wg.Wait()
	return out
}

// Healthy checks databases and modules. Details go to the log only.
func (s *Status) Healthy(ctx context.Context) bool {
	st := s.st
	ok := len(st.Broken) == 0
	for name, pool := range st.Pools {
		if err := pool.Ping(ctx); err != nil {
			ok = false
			st.Log.Warn("health: database unreachable", "database", name, "err", err)
		}
	}
	for name, e := range st.Modules {
		if st.Broken[name] != "" {
			continue
		}
		if hc, is := e.Module.(moduleapi.HealthChecker); is {
			if err := hc.Health(ctx); err != nil {
				ok = false
				st.Log.Warn("health: module unhealthy", "module", name, "err", err)
			}
		}
	}
	return ok
}

// ModulesFor returns the modules c may use: working and switched off.
func (s *Status) ModulesFor(c *Client) (working, off []string) {
	working, off = []string{}, []string{}
	for _, n := range moduleapi.Names(s.st.Modules) {
		switch {
		case !c.CanUse(n):
		case s.st.Broken[n] != "":
			off = append(off, n)
		default:
			working = append(working, n)
		}
	}
	return working, off
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
