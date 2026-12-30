package controllers

import (
	"database/sql"
	"log/slog"
	"net/http"

	"qn.expenditure/shared/httpx"
)

type HealthDto struct {
	Status string `json:"status"`
}

// RegisterHealth adds GET /health, which needs no token: liveness plus a
// database ping.
func RegisterHealth(mux *http.ServeMux, db *sql.DB, logger *slog.Logger) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
			logger.WarnContext(r.Context(), "health_database_unreachable", slog.Any("error", err))
			httpx.ServiceUnavailable(w, "database unavailable")
			return
		}
		httpx.Ok(w, HealthDto{Status: "ok"})
	})
}
