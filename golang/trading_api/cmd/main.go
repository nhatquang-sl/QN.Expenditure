package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"trading_api/cmd/server"
	"trading_api/internal/config"

	shareddb "qn.expenditure/shared/database"
	sharedtelemetry "qn.expenditure/shared/telemetry"
)

const serviceVersion = "0.0.1"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.LoadJSONConfig()
	version := cfg.Application.Version
	if version == "" {
		version = serviceVersion
	}

	logger, shutdown, err := sharedtelemetry.Setup(ctx, version)
	if err != nil {
		slog.Error("failed to set up telemetry", slog.Any("error", err))
		os.Exit(1)
	}
	defer shutdown(context.Background()) //nolint:errcheck // best effort on exit

	if err := validate(cfg); err != nil {
		logger.Error("invalid configuration", slog.Any("error", err))
		os.Exit(1)
	}

	// trading_api never migrates: the bot owns the schema. It connects as a
	// member of the trading_api role, which cannot write the trading journal.
	db, err := shareddb.OpenPostgres(cfg.ConnectionStrings.PGTradingApi)
	if err != nil {
		logger.Error("failed to connect to database", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()

	handler := server.New(server.Deps{
		DB:     db,
		Jwt:    cfg.Jwt,
		Now:    time.Now,
		Logger: logger,
	})
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.TradingApi.Port),
		Handler:           otelhttp.NewHandler(handler, "trading-api"),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	logger.Info("starting server",
		slog.String("addr", srv.Addr),
		slog.String("version", version),
	)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

// validate fails fast on settings without which every request would be
// rejected. It never echoes the secret.
func validate(cfg config.AppConfig) error {
	switch {
	case cfg.ConnectionStrings.PGTradingApi == "":
		return errors.New("ConnectionStrings.PGTradingApi (or PG_TRADING_API_CONNECTION) is required")
	case cfg.Jwt.Issuer == "", cfg.Jwt.Audience == "":
		return errors.New("Jwt.Issuer and Jwt.Audience are required")
	case len(cfg.Jwt.AccessTokenSecretKey) < 32:
		return errors.New("Jwt.AccessTokenSecretKey must be at least 32 bytes")
	}
	return nil
}
