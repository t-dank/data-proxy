// Package router maps URLs to handlers and puts the middleware in front of them.
package router

import (
	"log/slog"
	"net/http"
	"time"

	"data-proxy/frontend"
	"data-proxy/internal/config"
	"data-proxy/internal/handlers"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/netutil"
	"data-proxy/internal/services"
)

type Deps struct {
	Config   *config.Config
	Modules  map[string]moduleapi.Entry
	Broken   map[string]string // switched-off modules
	Auth     *services.Auth
	Keys     *services.Keys
	Password *services.Password
	Status   *services.Status
	Log      *slog.Logger
}

// API is the public port: modules under /v1/<name>/, plus /healthz, /v1/ping, /v1/modules.
func API(d Deps) http.Handler {
	requireKey := func(m string) func(http.Handler) http.Handler { return handlers.RequireKey(d.Auth, d.Log, m) }
	h := &handlers.API{Status: d.Status, QueryTimeout: d.Config.Server.QueryTimeout}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.Health)
	mux.Handle("GET /v1/ping", requireKey("")(http.HandlerFunc(h.Ping)))
	mux.Handle("GET /v1/modules", requireKey("")(http.HandlerFunc(h.Modules)))
	mountModules(mux, d.Modules, d.Broken, requireKey, d.Config.Server.QueryTimeout)

	return handlers.NoCache(handlers.LogRequests(d.Log)(mux))
}

// Admin is the status page port, behind the admin password.
func Admin(d Deps) http.Handler {
	h := &handlers.Admin{Keys: d.Keys, Status: d.Status, Log: d.Log}

	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(frontend.Files))
	mux.HandleFunc("GET /api/status", h.GetStatus)
	mux.HandleFunc("GET /api/clients/{client}/keys", h.ListKeys)
	mux.Handle("POST /api/clients/{client}/keys", handlers.SameOrigin(http.HandlerFunc(h.CreateKey)))
	mux.Handle("DELETE /api/clients/{client}/keys/{id}", handlers.SameOrigin(http.HandlerFunc(h.RevokeKey)))

	ips, _ := netutil.ParseAllowList(d.Config.Admin.AllowIPs) // checked in config.Parse
	login := handlers.AdminLogin(d.Password, ips, d.Log)
	return handlers.PageHeaders(login(mux))
}

func mountModules(mux *http.ServeMux, modules map[string]moduleapi.Entry, broken map[string]string,
	requireKey func(string) func(http.Handler) http.Handler, timeout time.Duration) {
	for _, name := range moduleapi.Names(modules) {
		prefix := "/v1/" + name
		if broken[name] != "" {
			mux.Handle(prefix+"/", requireKey(name)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				moduleapi.Error(w, http.StatusServiceUnavailable, "module unavailable")
			})))
			continue
		}
		wrap := func(h http.Handler) http.Handler { return requireKey(name)(handlers.Timeout(timeout)(h)) }
		modules[name].Module.Routes(moduleapi.NewRouter(mux, prefix, wrap, nil))
	}
}

// ModuleRoutes lists each module's URLs ("GET /v1/items/{id}") for the status page.
func ModuleRoutes(modules map[string]moduleapi.Entry) map[string][]string {
	out := map[string][]string{}
	for _, name := range moduleapi.Names(modules) {
		var list []string
		noop := func(h http.Handler) http.Handler { return h }
		modules[name].Module.Routes(moduleapi.NewRouter(http.NewServeMux(), "/v1/"+name, noop, &list))
		out[name] = list
	}
	return out
}
