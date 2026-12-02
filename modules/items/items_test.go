package items

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"data-proxy/internal/moduleapi"
)

type fakeStore struct {
	db   map[int64]Item
	down bool
}

func (f *fakeStore) get(_ context.Context, id int64) (Item, error) {
	if f.down {
		return Item{}, errors.New("connection refused")
	}
	it, ok := f.db[id]
	if !ok {
		return Item{}, errNotFound
	}
	return it, nil
}

func TestGet(t *testing.T) {
	s := &fakeStore{db: map[int64]Item{1: {ID: 1, Name: "First"}}}
	h := &handler{svc: &service{repo: s}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	srv := moduleapi.MountForTest("items", routesOnly(func(r moduleapi.Router) { r.Handle("GET", "/{id}", h.get) }))

	cases := []struct {
		path string
		code int
		body string
	}{
		{"/v1/items/1", 200, `{"id":1,"name":"First"}`},
		{"/v1/items/2", 404, "item not found"},
		{"/v1/items/abc", 400, "positive number"},
		{"/v1/items/0", 400, "positive number"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest("GET", c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("GET %s: %d %s", c.path, rec.Code, rec.Body)
		}
	}

	s.down = true
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/items/1", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("db down: %d", rec.Code)
	}
}

// routesOnly turns a routes function into a module, for tests.
type routesOnly func(moduleapi.Router)

func (f routesOnly) Init(moduleapi.Deps) error { return nil }
func (f routesOnly) Routes(r moduleapi.Router) { f(r) }
