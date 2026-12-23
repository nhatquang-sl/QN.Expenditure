package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	findcandidatetrade "trading_bot/internal/application/candidatetrade/find"
	orderclose "trading_bot/internal/application/order/close"
	ordercreate "trading_bot/internal/application/order/create"
	orderfill "trading_bot/internal/application/order/fill"
	syncportfolio "trading_bot/internal/application/portfolio/sync"
	positionmark "trading_bot/internal/application/position/mark"
	riskevaluate "trading_bot/internal/application/risk/evaluate"
	risksweep "trading_bot/internal/application/risk/sweep"
	"trading_bot/internal/config"
	tradingbotdb "trading_bot/internal/database"
	"trading_bot/internal/database/generated"
	"trading_bot/internal/indicator"
	"trading_bot/internal/services/kucoin"
	"trading_bot/internal/strategy/divergence"

	app "qn.expenditure/shared/app"
	shareddb "qn.expenditure/shared/database"
	sharedtelemetry "qn.expenditure/shared/telemetry"
)

const (
	serviceName    = "trading-bot"
	serviceVersion = "0.0.1"
	candleLimit    = 1000
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.LoadJSONConfig()
	if err := cfg.RiskLimits.Validate(); err != nil {
		slog.Error("invalid configuration", slog.Any("error", err))
		os.Exit(1)
	}

	version := cfg.Application.Version
	if version == "" {
		version = serviceVersion
	}

	logger, shutdown, err := sharedtelemetry.Setup(ctx, version)
	if err != nil {
		slog.Error("failed to set up telemetry", slog.Any("error", err))
		os.Exit(1)
	}
	defer shutdown(context.Background())

	db, err := shareddb.OpenPostgres(cfg.ConnectionStrings.PGTrading)
	if err != nil {
		logger.Error("failed to connect to database", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()

	if err := tradingbotdb.Migrate(db); err != nil {
		logger.Error("failed to run migrations", slog.Any("error", err))
		os.Exit(1)
	}

	// --- Dependency wiring ---

	queries := generated.New(db)
	kucoinSvc := kucoin.NewService(cfg.KuCoin)

	// Portfolio sync handler — runs at the start of every pipeline tick. It
	// journals the real exchange balances for observability only: the risk gate
	// evaluates the paper portfolio (lots, OPEN orders and the paper cash ledger).
	syncHandler := syncportfolio.NewHandler(kucoinSvc, queries, logger)

	// Candidate find handler.
	indCfg := cfg.IndicatorConfig()
	eng := indicator.NewEngine(indCfg)
	strat := divergence.New()
	findHandler := findcandidatetrade.NewHandler(kucoinSvc, eng, strat, queries, logger)

	// Risk evaluate handler.
	gate := riskevaluate.NewHardRiskGate()
	riskEvalHandler := riskevaluate.NewHandler(db, gate, cfg.RiskLimits, cfg.TradingBot.PaperStartingCashUsdt, logger)
	riskSweepHandler := risksweep.NewHandler(queries, riskEvalHandler,
		time.Duration(cfg.TradingBot.CandidateMaxAgeMinutes)*time.Minute, logger)

	// Order lifecycle handlers.
	orderCreateHandler := ordercreate.NewHandler(db, logger)
	orderFillHandler := orderfill.NewHandler(db, kucoinSvc, logger)
	orderCloseHandler := orderclose.NewHandler(db, kucoinSvc, logger)
	positionMarkHandler := positionmark.NewHandler(queries, kucoinSvc, logger)

	interval := time.Duration(cfg.TradingBot.PollIntervalSeconds) * time.Second
	logger.Info("trading bot started",
		slog.String("service", serviceName),
		slog.String("version", version),
		slog.Duration("poll_interval", interval),
		slog.Any("symbols", cfg.TradingBot.Symbols),
		slog.Any("timeframes", cfg.TradingBot.Timeframes),
		slog.Int("api_port", cfg.TradingBot.APIPort),
	)

	// Start HTTP API server in background.
	srv := startAPIServer(ctx, cfg.TradingBot.APIPort, orderCloseHandler, logger)
	defer srv.Shutdown(context.Background())

	tick := time.NewTicker(interval)
	defer tick.Stop()

	// Run immediately on startup, then on each tick.
	runPipeline(ctx, logger, cfg, syncHandler, findHandler, riskEvalHandler, riskSweepHandler, orderCreateHandler, orderFillHandler, positionMarkHandler)

	for {
		select {
		case <-tick.C:
			runPipeline(ctx, logger, cfg, syncHandler, findHandler, riskEvalHandler, riskSweepHandler, orderCreateHandler, orderFillHandler, positionMarkHandler)
		case <-ctx.Done():
			logger.Info("shutting down")
			return
		}
	}
}

func runPipeline(
	ctx context.Context,
	logger *slog.Logger,
	cfg config.AppConfig,
	syncHandler app.Handler[syncportfolio.Command, syncportfolio.Result],
	findHandler app.Handler[findcandidatetrade.Command, findcandidatetrade.Result],
	riskEvalHandler app.Handler[riskevaluate.Command, riskevaluate.Result],
	riskSweepHandler app.Handler[risksweep.Command, risksweep.Result],
	orderCreateHandler app.Handler[ordercreate.Command, ordercreate.Result],
	orderFillHandler app.Handler[orderfill.Command, orderfill.Result],
	positionMarkHandler app.Handler[positionmark.Command, positionmark.Result],
) {
	// Journal real exchange balances (observability only; the gate does not read them).
	if _, err := syncHandler.Handle(ctx, syncportfolio.Command{}); err != nil {
		logger.WarnContext(ctx, "portfolio sync failed, continuing with stale data",
			slog.Any("error", err))
	}

	// Per symbol×timeframe: find candidate → risk evaluate.
	var wg sync.WaitGroup
	for _, symbol := range cfg.TradingBot.Symbols {
		for _, timeframe := range cfg.TradingBot.Timeframes {
			wg.Add(1)
			go func(sym, tf string) {
				defer wg.Done()

				findResult, err := findHandler.Handle(ctx, findcandidatetrade.Command{
					Symbol:      sym,
					Timeframe:   tf,
					CandleLimit: candleLimit,
				})
				if err != nil {
					logger.ErrorContext(ctx, "find pipeline error",
						slog.String("symbol", sym),
						slog.String("timeframe", tf),
						slog.Any("error", err),
					)
					return
				}

				if findResult.TradeId == "" {
					return // no new candidate — nothing to evaluate
				}

				if _, err := riskEvalHandler.Handle(ctx, riskevaluate.Command{
					TradeId: findResult.TradeId,
				}); err != nil {
					logger.ErrorContext(ctx, "risk evaluate pipeline error",
						slog.String("symbol", sym),
						slog.String("timeframe", tf),
						slog.String("trade_id", findResult.TradeId),
						slog.Any("error", err),
					)
				}
			}(symbol, timeframe)
		}
	}
	wg.Wait()

	// Retry candidates whose inline evaluation failed (or a previous tick's).
	if _, err := riskSweepHandler.Handle(ctx, risksweep.Command{}); err != nil {
		logger.ErrorContext(ctx, "risk/sweep pipeline error", slog.Any("error", err))
	}

	// Once per tick: create orders for newly approved decisions, then check fills.
	if _, err := orderCreateHandler.Handle(ctx, ordercreate.Command{}); err != nil {
		logger.ErrorContext(ctx, "order/create pipeline error", slog.Any("error", err))
	}
	if _, err := orderFillHandler.Handle(ctx, orderfill.Command{}); err != nil {
		logger.ErrorContext(ctx, "order/fill pipeline error", slog.Any("error", err))
	}
	// Mark open lots (including ones filled just now) to market, so the next
	// tick's gate sees current exposure.
	if _, err := positionMarkHandler.Handle(ctx, positionmark.Command{}); err != nil {
		logger.ErrorContext(ctx, "position/mark pipeline error", slog.Any("error", err))
	}
}

// startAPIServer launches the HTTP server in a background goroutine and returns
// the *http.Server so the caller can shut it down gracefully.
func startAPIServer(
	ctx context.Context,
	port int,
	closeHandler app.Handler[orderclose.Command, orderclose.Result],
	logger *slog.Logger,
) *http.Server {
	mux := http.NewServeMux()

	// POST /orders/{paper_order_id}/close
	mux.HandleFunc("/orders/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// Extract paper_order_id from path: /orders/{id}/close
		path := strings.TrimPrefix(r.URL.Path, "/orders/")
		path = strings.TrimSuffix(path, "/close")
		paperOrderId := strings.TrimSpace(path)
		if paperOrderId == "" || !strings.HasSuffix(r.URL.Path, "/close") {
			http.Error(w, "invalid path — expected /orders/{id}/close", http.StatusBadRequest)
			return
		}

		result, err := closeHandler.Handle(r.Context(), orderclose.Command{PaperOrderId: paperOrderId})
		switch {
		case errors.Is(err, orderclose.ErrOrderNotFound):
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		case errors.Is(err, orderclose.ErrOrderNotClosable):
			http.Error(w, err.Error(), http.StatusConflict)
			return
		case err != nil:
			logger.ErrorContext(r.Context(), "order/close error",
				slog.String("paper_order_id", paperOrderId),
				slog.Any("error", err),
			)
			http.Error(w, fmt.Sprintf("close failed: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]float64{"net_pnl": result.NetPnL})
	})

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: mux,
	}

	go func() {
		logger.Info("API server listening", slog.Int("port", port))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("API server error", slog.Any("error", err))
		}
	}()

	// Shut down when main context is cancelled.
	go func() {
		<-ctx.Done()
		srv.Shutdown(context.Background())
	}()

	return srv
}
