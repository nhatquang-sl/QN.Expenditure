package server

import (
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"trading_api/cmd/controllers"
	"trading_api/cmd/middleware"
	accountget "trading_api/internal/application/account/get"
	"trading_api/internal/config"
)

// Deps is everything the HTTP stack needs. cmd/main.go and the HTTP tests
// build the handler through New, so tests exercise the served stack.
type Deps struct {
	DB     *sql.DB
	Jwt    config.JwtConfig
	Now    func() time.Time
	Logger *slog.Logger
}

// New returns trading_api's HTTP handler. Routes are registered without the
// /trading-api prefix: nginx and the Vite dev server strip it before proxying.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()
	auth := middleware.RequireUser(d.Jwt, d.Now)
	controllers.RegisterHealth(mux, d.DB, d.Logger)
	controllers.RegisterAccount(mux, auth, accountget.NewHandler(d.DB), d.Logger)
	return middleware.RequestLog(d.Logger, mux)
}
