package moduleapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"data-proxy/internal/database"
)

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func Error(w http.ResponseWriter, status int, msg string) {
	JSON(w, status, map[string]string{"error": msg})
}

// DBError answers 500 if the database rejected the query, 503 if it is down.
// Details go to the log only.
func DBError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	client := CallerFrom(r.Context()).Client
	if database.IsQueryError(err) {
		log.Error("query failed", "path", r.URL.Path, "client", client, "err", err)
		Error(w, http.StatusInternalServerError, "query failed")
		return
	}
	log.Error("database unavailable", "path", r.URL.Path, "client", client, "err", err)
	Error(w, http.StatusServiceUnavailable, "database unavailable")
}
