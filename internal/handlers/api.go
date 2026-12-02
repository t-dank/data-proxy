// API serves /healthz, /v1/ping and /v1/modules.
package handlers

import (
	"context"
	"net/http"
	"time"

	"data-proxy/internal/moduleapi"
	"data-proxy/internal/services"
)

type API struct {
	Status       *services.Status
	QueryTimeout time.Duration
}

// Health is always HTTP 200, so a container is not restarted for one bad module.
func (h *API) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.QueryTimeout)
	defer cancel()
	st := "ok"
	if !h.Status.Healthy(ctx) {
		st = "degraded"
	}
	moduleapi.JSON(w, http.StatusOK, map[string]string{"status": st})
}

// Ping checks the network path and the key without touching any database.
func (h *API) Ping(w http.ResponseWriter, r *http.Request) {
	c := moduleapi.CallerFrom(r.Context())
	moduleapi.JSON(w, http.StatusOK, map[string]any{"status": "ok", "client": c.Client, "key_id": c.KeyID,
		"time": time.Now().UTC().Format(time.RFC3339)})
}

func (h *API) Modules(w http.ResponseWriter, r *http.Request) {
	c := services.ClientFrom(r.Context())
	working, off := h.Status.ModulesFor(c)
	moduleapi.JSON(w, http.StatusOK, map[string]any{"client": c.Name(), "modules": working, "unavailable": off})
}
