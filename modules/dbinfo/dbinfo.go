// Package dbinfo is the smallest example module, all in one file:
// GET /v1/dbinfo returns the database version. Good for simple modules;
// for bigger ones use the layers of modules/items.
package dbinfo

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"data-proxy/internal/database"
	"data-proxy/internal/moduleapi"
)

const query = `SELECT version()`

type Module struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Init(deps moduleapi.Deps) error {
	pool, err := deps.DB()
	m.pool, m.log = pool, deps.Log
	return err
}

func (m *Module) Validate(ctx context.Context) error { return database.Check(ctx, m.pool, query) }

func (m *Module) Routes(r moduleapi.Router) {
	r.Handle("GET", "", m.get)
}

func (m *Module) get(w http.ResponseWriter, r *http.Request) {
	var version string
	if err := m.pool.QueryRow(r.Context(), query).Scan(&version); err != nil {
		moduleapi.DBError(w, r, m.log, err)
		return
	}
	moduleapi.JSON(w, http.StatusOK, map[string]string{"version": version})
}
