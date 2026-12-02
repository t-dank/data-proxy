// Package items is an example module: GET /v1/items/{id}. Copy it to start a new one.
//
//	handler.go     HTTP: reads the request, writes the answer
//	service.go     rules: checks input, calls the repository
//	repository.go  SQL: the only place that talks to the database
package items

import (
	"context"

	"data-proxy/internal/database"
	"data-proxy/internal/moduleapi"
)

type Module struct {
	repo    *repository
	handler *handler
}

func New() *Module { return &Module{} }

func (m *Module) Init(deps moduleapi.Deps) error {
	pool, err := deps.DB()
	if err != nil {
		return err
	}
	m.repo = &repository{pool: pool}
	m.handler = &handler{svc: &service{repo: m.repo}, log: deps.Log}
	return nil
}

// Validate checks the SQL at startup.
func (m *Module) Validate(ctx context.Context) error {
	return database.Check(ctx, m.repo.pool, getQuery)
}

func (m *Module) Routes(r moduleapi.Router) {
	r.Handle("GET", "/{id}", m.handler.get)
}
