package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	accountbootstrap "trading_bot/internal/application/account/bootstrap"
	findcandidatetrade "trading_bot/internal/application/candidatetrade/find"
	closerequestprocess "trading_bot/internal/application/closerequest/process"
	marketlist "trading_bot/internal/application/market/list"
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
	"trading_bot/pkg/credentials"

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
	// Market data is public: the shared client holds no account keys.
	kucoinSvc := kucoin.NewService(kucoin.Config{BaseUrl: cfg.KuCoin.BaseUrl})

	// Users' KuCoin credentials are stored encrypted. Without a key, balance
	// journalling is off; paper trading is unaffected.
	cipher, err := newCredentialsCipher(cfg)
	if err != nil {
		logger.Error("invalid credentials key", slog.Any("error", err))
		os.Exit(1)
	}

	// Portfolio sync handler: runs at the start of every pipeline tick. It
	// journals each user's real exchange balances for observability only: the
	// risk gate evaluates the paper portfolio (lots, OPEN orders and the paper
	// cash ledger).
	var syncHandler app.Handler[syncportfolio.Command, syncportfolio.Result]
	if cipher != nil {
		syncHandler = syncportfolio.NewHandler(db, cipher, func(k credentials.Keys) syncportfolio.ExchangeAccount {
			return kucoin.NewService(kucoin.Config{
				BaseUrl: cfg.KuCoin.BaseUrl, APIKey: k.APIKey, APISecret: k.APISecret, Passphrase: k.Passphrase,
			})
		}, logger)
	} else {
		logger.Warn("TRADING_CREDENTIALS_KEY not set: exchange balance journalling is off")
	}

	// Market list and candidate find handlers.
	marketListHandler := marketlist.NewHandler(queries, logger)
	indCfg := cfg.IndicatorConfig()
	eng := indicator.NewEngine(indCfg)
	strat := divergence.New()
	findHandler := findcandidatetrade.NewHandler(kucoinSvc, eng, strat, queries, logger)

	// Risk evaluate and sweep handlers. Evaluation runs per (candidate, user):
	// the sweep evaluates every fresh candidate for each user subscribed to it.
	// A candidate older than CandidateMaxAgeMinutes is stale: it is no longer
	// evaluated, and an approval of it that was never ordered expires.
	candidateMaxAge := time.Duration(cfg.TradingBot.CandidateMaxAgeMinutes) * time.Minute
	gate := riskevaluate.NewHardRiskGate()
	riskEvalHandler := riskevaluate.NewHandler(db, gate, candidateMaxAge, logger)
	riskSweepHandler := risksweep.NewHandler(queries, riskEvalHandler, candidateMaxAge, logger)

	// Order lifecycle handlers.
	orderCreateHandler := ordercreate.NewHandler(db, candidateMaxAge, logger)
	orderFillHandler := orderfill.NewHandler(db, kucoinSvc, logger)
	orderCloseHandler := orderclose.NewHandler(db, kucoinSvc, logger)
	closeRequestHandler := closerequestprocess.NewHandler(queries, orderCloseHandler, logger)
	positionMarkHandler := positionmark.NewHandler(queries, kucoinSvc, logger)

	// Until trading_api can create accounts, seed the operator's account from config.
	if userId := cfg.TradingBot.BootstrapUserId; userId != "" {
		cmd := accountbootstrap.Command{
			UserId:       userId,
			StartingCash: cfg.TradingBot.PaperStartingCashUsdt,
			Limits:       cfg.RiskLimits,
			Symbols:      cfg.TradingBot.Symbols,
			Timeframes:   cfg.TradingBot.Timeframes,
		}
		if k := cfg.KuCoin; k.APIKey != "" {
			// Seeded as the operator's encrypted credentials (skipped without a cipher).
			cmd.Credentials = &credentials.Keys{APIKey: k.APIKey, APISecret: k.APISecret, Passphrase: k.Passphrase}
		}
		if _, err := accountbootstrap.NewHandler(db, cipher, logger).Handle(ctx, cmd); err != nil {
			logger.Error("failed to bootstrap trading account", slog.Any("error", err))
			os.Exit(1)
		}
	}

	interval := time.Duration(cfg.TradingBot.PollIntervalSeconds) * time.Second
	logger.Info("trading bot started",
		slog.String("service", serviceName),
		slog.String("version", version),
		slog.Duration("poll_interval", interval),
	)

	p := pipeline{
		logger:       logger,
		sync:         syncHandler,
		markets:      marketListHandler,
		find:         findHandler,
		sweep:        riskSweepHandler,
		create:       orderCreateHandler,
		fill:         orderFillHandler,
		closeRequest: closeRequestHandler,
		mark:         positionMarkHandler,
	}

	tick := time.NewTicker(interval)
	defer tick.Stop()

	// Run immediately on startup, then on each tick.
	p.run(ctx)

	for {
		select {
		case <-tick.C:
			p.run(ctx)
		case <-ctx.Done():
			logger.Info("shutting down")
			return
		}
	}
}

type pipeline struct {
	logger       *slog.Logger
	sync         app.Handler[syncportfolio.Command, syncportfolio.Result] // nil when balance journalling is off
	markets      app.Handler[marketlist.Command, marketlist.Result]
	find         app.Handler[findcandidatetrade.Command, findcandidatetrade.Result]
	sweep        app.Handler[risksweep.Command, risksweep.Result]
	create       app.Handler[ordercreate.Command, ordercreate.Result]
	fill         app.Handler[orderfill.Command, orderfill.Result]
	closeRequest app.Handler[closerequestprocess.Command, closerequestprocess.Result]
	mark         app.Handler[positionmark.Command, positionmark.Result]
}

// run executes one tick. Each step logs its own failure and the tick carries on.
func (p pipeline) run(ctx context.Context) {
	logger := p.logger

	// Journal real exchange balances (observability only; the gate does not read them).
	if p.sync != nil {
		if _, err := p.sync.Handle(ctx, syncportfolio.Command{}); err != nil {
			logger.WarnContext(ctx, "portfolio sync failed, continuing with stale data", slog.Any("error", err))
		}
	}

	// Find candidates once per subscribed market, shared by every subscriber.
	markets, err := p.markets.Handle(ctx, marketlist.Command{})
	if err != nil {
		logger.ErrorContext(ctx, "market/list pipeline error", slog.Any("error", err))
	}
	var wg sync.WaitGroup
	for _, m := range markets.Markets {
		wg.Add(1)
		go func(sym, tf string) {
			defer wg.Done()
			if _, err := p.find.Handle(ctx, findcandidatetrade.Command{
				Symbol:      sym,
				Timeframe:   tf,
				CandleLimit: candleLimit,
			}); err != nil {
				logger.ErrorContext(ctx, "find pipeline error",
					slog.String("symbol", sym),
					slog.String("timeframe", tf),
					slog.Any("error", err),
				)
			}
		}(m.Symbol, m.Timeframe)
	}
	wg.Wait()

	// Evaluate each fresh candidate for every subscribed user without a decision.
	if _, err := p.sweep.Handle(ctx, risksweep.Command{}); err != nil {
		logger.ErrorContext(ctx, "risk/sweep pipeline error", slog.Any("error", err))
	}

	// Create orders for newly approved decisions, then check fills.
	if _, err := p.create.Handle(ctx, ordercreate.Command{}); err != nil {
		logger.ErrorContext(ctx, "order/create pipeline error", slog.Any("error", err))
	}
	if _, err := p.fill.Handle(ctx, orderfill.Command{}); err != nil {
		logger.ErrorContext(ctx, "order/fill pipeline error", slog.Any("error", err))
	}
	// Close lots users asked to close through trading_api.
	if _, err := p.closeRequest.Handle(ctx, closerequestprocess.Command{}); err != nil {
		logger.ErrorContext(ctx, "closerequest/process pipeline error", slog.Any("error", err))
	}
	// Mark open lots (including ones filled just now) to market, so the next
	// tick's gate sees current exposure.
	if _, err := p.mark.Handle(ctx, positionmark.Command{}); err != nil {
		logger.ErrorContext(ctx, "position/mark pipeline error", slog.Any("error", err))
	}
}

// newCredentialsCipher builds the cipher for users' exchange credentials from
// TradingBot.CredentialsKey (base64, 32 bytes). It returns nil when no key is set.
func newCredentialsCipher(cfg config.AppConfig) (*credentials.Cipher, error) {
	if cfg.TradingBot.CredentialsKey == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(cfg.TradingBot.CredentialsKey)
	if err != nil {
		return nil, fmt.Errorf("TradingBot.CredentialsKey is not base64: %w", err)
	}
	return credentials.NewCipher(key, cfg.TradingBot.CredentialsKeyVersion)
}
