// Package app wires everything together.
// Request flow: client -> router -> handlers -> services -> repositories / modules -> database.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"data-proxy/internal/config"
	"data-proxy/internal/database"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/repositories"
	"data-proxy/internal/router"
	"data-proxy/internal/server"
	"data-proxy/internal/services"
)

type App struct {
	API   http.Handler
	Admin http.Handler

	pools   map[string]*pgxpool.Pool
	closers []moduleapi.Closer
	log     *slog.Logger
}

// Run starts the proxy and serves until SIGINT or SIGTERM.
func Run(cfgPath string, modules map[string]moduleapi.Entry, access moduleapi.Access) error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := Build(ctx, cfg, modules, access, log)
	if err != nil {
		return err
	}
	defer a.Close()
	return server.Run(ctx, cfg.Server.TLS, log,
		server.Server{Name: "api", Addr: cfg.Server.Listen, Handler: a.API},
		server.Server{Name: "status page", Addr: cfg.Admin.Listen, Handler: a.Admin})
}

// Build assembles the proxy. Config or module list mistakes stop startup;
// a module that fails to start is switched off (503) and the rest keep working.
func Build(ctx context.Context, cfg *config.Config, modules map[string]moduleapi.Entry, access moduleapi.Access, log *slog.Logger) (_ *App, err error) {
	a := &App{pools: map[string]*pgxpool.Pool{}, log: log}
	defer func() {
		if err != nil {
			a.Close()
		}
	}()
	names := moduleapi.Names(modules)
	if err := checkModuleList(names, modules); err != nil {
		return nil, err
	}

	keyStore, err := repositories.OpenKeyStore(cfg.Admin.StateDir)
	if err != nil {
		return nil, err
	}
	authSvc, err := services.NewAuth(cfg, names, access, keyStore, log)
	if err != nil {
		return nil, err
	}
	keysSvc := services.NewKeys(authSvc, keyStore)
	passwordSvc := services.NewPassword(repositories.NewAdminStore(cfg.Admin.StateDir))

	dbErrors := a.openDatabases(ctx, cfg, modules)
	broken := a.startModules(ctx, cfg, modules, dbErrors)
	for _, name := range slices.Sorted(maps.Keys(cfg.Clients)) {
		log.Info("access", "client", name, "modules", access[name], "limits", cfg.Clients[name].Limits())
	}

	statusSvc := services.NewStatus(services.StatusState{Config: cfg, Modules: modules, Pools: a.pools, DBErrors: dbErrors,
		Broken: broken, Routes: router.ModuleRoutes(modules), Started: time.Now(), Auth: authSvc, Keys: keysSvc, Log: log})

	deps := router.Deps{Config: cfg, Modules: modules, Broken: broken, Auth: authSvc, Keys: keysSvc,
		Password: passwordSvc, Status: statusSvc, Log: log}
	a.API = router.API(deps)
	a.Admin = router.Admin(deps)
	return a, nil
}

func (a *App) Close() {
	for _, c := range a.closers {
		if err := c.Close(); err != nil {
			a.log.Warn("module close failed", "err", err)
		}
	}
	for _, pool := range a.pools {
		pool.Close()
	}
}

var moduleNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func checkModuleList(names []string, modules map[string]moduleapi.Entry) error {
	if len(names) == 0 {
		return fmt.Errorf("the module list is empty")
	}
	for _, n := range names {
		if !moduleNameRE.MatchString(n) || n == "modules" || n == "ping" {
			return fmt.Errorf("invalid module name %q", n)
		}
		if modules[n].Module == nil {
			return fmt.Errorf("module %s has no Module in registry.go", n)
		}
	}
	return nil
}

// openDatabases opens the databases modules use. A failed one only breaks its modules.
func (a *App) openDatabases(ctx context.Context, cfg *config.Config, modules map[string]moduleapi.Entry) map[string]error {
	used := map[string]bool{}
	for _, e := range modules {
		for _, db := range e.Databases {
			used[db] = true
		}
	}
	dbErrors := map[string]error{}
	for _, name := range slices.Sorted(maps.Keys(cfg.Databases)) {
		if !used[name] {
			a.log.Warn("database is in config.yaml but no module uses it", "database", name)
			continue
		}
		db := cfg.Databases[name]
		if db.URL == "" {
			dbErrors[name] = fmt.Errorf("databases.%s.url is empty (is the env var set?)", name)
			continue
		}
		pool, err := database.Open(ctx, db.URL, db.MaxConns)
		if err != nil {
			dbErrors[name] = fmt.Errorf("database %s: %w", name, err)
			continue
		}
		a.pools[name] = pool
	}
	return dbErrors
}

// startModules returns the modules that could not start, and why.
func (a *App) startModules(ctx context.Context, cfg *config.Config, modules map[string]moduleapi.Entry, dbErrors map[string]error) map[string]string {
	broken := map[string]string{}
	for _, name := range moduleapi.Names(modules) {
		if err := a.startModule(ctx, cfg, name, modules[name], dbErrors); err != nil {
			broken[name] = err.Error()
			a.log.Error("module switched off", "module", name, "err", err)
		}
	}
	return broken
}

func (a *App) startModule(ctx context.Context, cfg *config.Config, name string, e moduleapi.Entry, dbErrors map[string]error) error {
	if err := cfg.CheckDatabases(e.Databases); err != nil {
		return err
	}
	pools := map[string]*pgxpool.Pool{}
	for _, db := range e.Databases {
		if err := dbErrors[db]; err != nil {
			return err
		}
		pools[db] = a.pools[db]
	}
	if err := e.Module.Init(moduleapi.NewDeps(a.log.With("module", name), name, e.Databases, pools)); err != nil {
		return fmt.Errorf("init: %w", err)
	}
	if c, ok := e.Module.(moduleapi.Closer); ok {
		a.closers = append(a.closers, c)
	}
	if v, ok := e.Module.(moduleapi.Validator); ok {
		vctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := v.Validate(vctx)
		cancel()
		if database.IsQueryError(err) {
			return fmt.Errorf("query check failed: %w", err)
		}
		if err != nil {
			a.log.Warn("could not check module queries at startup", "module", name, "err", err)
		}
	}
	return nil
}
