// Admin has the status page endpoints: status and client keys.
package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"data-proxy/internal/models"
	"data-proxy/internal/moduleapi"
	"data-proxy/internal/netutil"
	"data-proxy/internal/services"
)

type Admin struct {
	Keys   *services.Keys
	Status *services.Status
	Log    *slog.Logger
}

func (h *Admin) GetStatus(w http.ResponseWriter, r *http.Request) {
	moduleapi.JSON(w, http.StatusOK, h.Status.Report(r.Context()))
}

func (h *Admin) ListKeys(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("client")
	list, err := h.Keys.List(name)
	if err != nil {
		h.keyError(w, err)
		return
	}
	moduleapi.JSON(w, http.StatusOK, map[string]any{"client": name, "keys": list})
}

func (h *Admin) CreateKey(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("client")
	var req struct {
		Label string `json:"label"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			moduleapi.Error(w, http.StatusBadRequest, `body must be {"label": "..."} or empty`)
			return
		}
	}
	ip := netutil.RemoteIP(r).String()
	created, err := h.Keys.Create(name, req.Label, ip)
	if err != nil {
		h.Log.Error("key not created", "client", name, "err", err)
		h.keyError(w, err)
		return
	}
	h.Log.Warn("client key created", "client", name, "key_id", created.ID, "label", created.Label, "admin_ip", ip)
	moduleapi.JSON(w, http.StatusCreated, struct {
		*models.CreatedKey
		Note string `json:"note"`
	}{created, "Shown once. Give it to the client app as its API key; it works now."})
}

func (h *Admin) RevokeKey(w http.ResponseWriter, r *http.Request) {
	name, id := r.PathValue("client"), r.PathValue("id")
	if err := h.Keys.Revoke(name, id); err != nil {
		h.keyError(w, err)
		return
	}
	h.Log.Warn("client key revoked", "client", name, "key_id", id, "admin_ip", netutil.RemoteIP(r).String())
	w.WriteHeader(http.StatusNoContent)
}

func (h *Admin) keyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrNoClient), errors.Is(err, services.ErrKeyNotFound):
		moduleapi.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, services.ErrTooManyKeys):
		moduleapi.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, services.ErrKeyLabel):
		moduleapi.Error(w, http.StatusBadRequest, err.Error())
	default:
		h.Log.Error("key store failed", "err", err)
		moduleapi.Error(w, http.StatusInternalServerError, "could not save the change")
	}
}
