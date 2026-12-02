package items

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"data-proxy/internal/moduleapi"
)

type handler struct {
	svc *service
	log *slog.Logger
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		moduleapi.Error(w, http.StatusBadRequest, errBadID.Error())
		return
	}
	item, err := h.svc.get(r.Context(), id)
	switch {
	case errors.Is(err, errBadID):
		moduleapi.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, errNotFound):
		moduleapi.Error(w, http.StatusNotFound, err.Error())
	case err != nil:
		moduleapi.DBError(w, r, h.log, err)
	default:
		moduleapi.JSON(w, http.StatusOK, item)
	}
}
