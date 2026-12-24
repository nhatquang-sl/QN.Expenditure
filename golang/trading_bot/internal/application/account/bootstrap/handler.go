package accountbootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	riskevaluate "trading_bot/internal/application/risk/evaluate"
	"trading_bot/internal/database/generated"
	"trading_bot/pkg/credentials"

	app "qn.expenditure/shared/app"
)

// Command describes the operator's account, from config. Credentials are their
// KuCoin keys; nil stores none.
type Command struct {
	UserId       string
	StartingCash float64
	Limits       riskevaluate.RiskLimits
	Symbols      []string
	Timeframes   []string
	Credentials  *credentials.Keys
}

// Result reports whether the account was created by this call.
type Result struct {
	Created bool
}

type handler struct {
	db      *sql.DB
	queries *generated.Queries
	cipher  *credentials.Cipher
	logger  *slog.Logger
}

// NewHandler returns a Handler that creates the operator's trading account, risk
// limits, subscriptions (every symbol × timeframe) and, when keys are given,
// KuCoin credentials sealed with cipher, all when the account does not exist
// yet. With a nil cipher (no TRADING_CREDENTIALS_KEY) the keys are skipped with
// a warning: plain-text keys are never stored. An existing account is never changed: once it exists, its settings
// belong to trading_api. This keeps the bot trading for the operator until
// trading_api can create accounts.
func NewHandler(db *sql.DB, cipher *credentials.Cipher, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{db: db, queries: generated.New(db), cipher: cipher, logger: logger}
}

func (h *handler) Handle(ctx context.Context, cmd Command) (Result, error) {
	if err := cmd.Limits.Validate(); err != nil {
		return Result{}, fmt.Errorf("account/bootstrap: %w", err)
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, fmt.Errorf("account/bootstrap: beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := h.queries.WithTx(tx)

	now := time.Now().UTC()
	created, err := q.InsertTradingAccountIfMissing(ctx, generated.InsertTradingAccountIfMissingParams{
		UserId: cmd.UserId, StartingCashUsdt: cmd.StartingCash, CreatedAt: now,
	})
	if err != nil {
		return Result{}, fmt.Errorf("account/bootstrap: inserting trading account: %w", err)
	}
	if created == 0 {
		return Result{}, nil
	}

	if err := q.InsertRiskLimits(ctx, cmd.Limits.InsertParams(cmd.UserId, now)); err != nil {
		return Result{}, fmt.Errorf("account/bootstrap: inserting risk limits: %w", err)
	}

	for _, symbol := range cmd.Symbols {
		for _, timeframe := range cmd.Timeframes {
			if err := q.InsertSymbolSubscription(ctx, generated.InsertSymbolSubscriptionParams{
				UserId: cmd.UserId, Symbol: symbol, Timeframe: timeframe, CreatedAt: now,
			}); err != nil {
				return Result{}, fmt.Errorf("account/bootstrap: subscribing to %s %s: %w", symbol, timeframe, err)
			}
		}
	}

	if cmd.Credentials != nil {
		if err := h.storeCredentials(ctx, q, cmd.UserId, *cmd.Credentials, now); err != nil {
			return Result{}, fmt.Errorf("account/bootstrap: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return Result{}, fmt.Errorf("account/bootstrap: committing: %w", err)
	}
	h.logger.InfoContext(ctx, "trading_account_bootstrapped",
		slog.String("user_id", cmd.UserId),
		slog.Float64("starting_cash", cmd.StartingCash),
		slog.Int("subscriptions", len(cmd.Symbols)*len(cmd.Timeframes)),
	)
	return Result{Created: true}, nil
}

func (h *handler) storeCredentials(ctx context.Context, q *generated.Queries, userId string, keys credentials.Keys, now time.Time) error {
	if h.cipher == nil {
		h.logger.WarnContext(ctx, "account/bootstrap: no credentials encryption key, exchange keys not stored",
			slog.String("user_id", userId))
		return nil
	}
	sealed, err := h.cipher.SealKeys(keys)
	if err != nil {
		return fmt.Errorf("sealing exchange credentials: %w", err)
	}
	if err := q.InsertExchangeCredentials(ctx, generated.InsertExchangeCredentialsParams{
		UserId: userId, ApiKeyEnc: sealed.APIKey, ApiSecretEnc: sealed.APISecret, PassphraseEnc: sealed.Passphrase,
		KeyVersion: int32(sealed.KeyVersion), CreatedAt: now,
	}); err != nil {
		return fmt.Errorf("inserting exchange credentials: %w", err)
	}
	return nil
}
