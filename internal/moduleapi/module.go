// Package moduleapi is what a module plugs into: the Module interface, its databases (Deps),
// its URLs (Router) and helpers to answer requests.
package moduleapi

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Module interface {
	Init(deps Deps) error
	Routes(r Router)
}

// Optional interfaces a module may implement.
type (
	// Validator checks SQL at startup. A rejected query switches the module off.
	Validator interface {
		Validate(ctx context.Context) error
	}
	// HealthChecker adds the module to /healthz.
	HealthChecker interface {
		Health(ctx context.Context) error
	}
	// Closer is called on shutdown.
	Closer interface {
		Close() error
	}
)

// Entry is a module and the only databases it may read.
type Entry struct {
	Module    Module
	Databases []string // names from `databases:` in config.yaml
}

// Access maps a client name to the modules it may use.
type Access map[string][]string

func Names(modules map[string]Entry) []string {
	return slices.Sorted(maps.Keys(modules))
}

type Deps struct {
	Log    *slog.Logger
	module string
	names  []string                 // this module's databases, from its Entry
	pools  map[string]*pgxpool.Pool // only those databases
}

func NewDeps(log *slog.Logger, module string, names []string, pools map[string]*pgxpool.Pool) Deps {
	return Deps{Log: log, module: module, names: names, pools: pools}
}

// DB returns the module's only database. Every pool is read-only.
func (d Deps) DB() (*pgxpool.Pool, error) {
	if len(d.names) != 1 {
		return nil, fmt.Errorf("module %s lists %d databases in registry.go; use DBNamed", d.module, len(d.names))
	}
	return d.pools[d.names[0]], nil
}

// DBNamed is for modules that list several databases.
func (d Deps) DBNamed(name string) (*pgxpool.Pool, error) {
	p, ok := d.pools[name]
	if !ok {
		return nil, fmt.Errorf("module %s may not use database %q (its databases in registry.go: %v)", d.module, name, d.names)
	}
	return p, nil
}

// Router mounts a module's handlers under /v1/<module>.
type Router struct {
	mux    *http.ServeMux
	prefix string
	wrap   func(http.Handler) http.Handler
	routes *[]string // each "METHOD /path" is appended, for the status page
}

// wrap adds the key check and timeout; routes collects URLs for the status page.
func NewRouter(mux *http.ServeMux, prefix string, wrap func(http.Handler) http.Handler, routes *[]string) Router {
	return Router{mux: mux, prefix: prefix, wrap: wrap, routes: routes}
}

// Handle registers h, e.g. Handle("GET", "/{id}", h).
func (r Router) Handle(method, path string, h http.HandlerFunc) {
	r.mux.Handle(method+" "+r.prefix+path, r.wrap(h))
	if r.routes != nil {
		*r.routes = append(*r.routes, method+" "+r.prefix+path)
	}
}
