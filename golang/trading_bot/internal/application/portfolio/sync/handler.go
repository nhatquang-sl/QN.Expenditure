package syncportfolio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"trading_bot/internal/database/generated"
	"trading_bot/internal/services/kucoin"
	"trading_bot/pkg/credentials"

	app "qn.expenditure/shared/app"
)

// Command carries no inputs: the sync covers every user with exchange credentials.
type Command struct{}

// Result reports what was synced.
type Result struct {
	UsersSynced    int
	UsersFailed    int
	BalancesSynced int
}

// ExchangeAccount is one user's KuCoin account. Satisfied by *kucoin.Service.
type ExchangeAccount interface {
	GetBalances(ctx context.Context) ([]kucoin.Balance, error)
	GetOpenOrders(ctx context.Context) ([]kucoin.OpenOrder, error)
}

// AccountFactory opens a user's exchange account from their decrypted credentials.
type AccountFactory func(keys credentials.Keys) ExchangeAccount

// Reasons recorded in last_error. trading_api shows them to the user as they
// are, so they never carry raw errors (URLs, response bodies); the full error
// is logged instead.
const (
	reasonUnreadable = "stored API keys could not be read; enter them again"
	reasonExchange   = "KuCoin rejected the request or could not be reached; check your API key"
	reasonInternal   = "balance sync failed; it will be retried"
)

var (
	errUnreadable = errors.New("credentials unreadable")
	errExchange   = errors.New("exchange request failed")
)

// failureReason maps a syncUser error to the user-safe reason stored for it.
func failureReason(err error) string {
	switch {
	case errors.Is(err, errUnreadable):
		return reasonUnreadable
	case errors.Is(err, errExchange):
		return reasonExchange
	default:
		return reasonInternal
	}
}

type handler struct {
	db          *sql.DB
	queries     *generated.Queries
	cipher      *credentials.Cipher
	openAccount AccountFactory
	logger      *slog.Logger
}

// NewHandler returns a Handler that journals each user's real KuCoin balances,
// replacing that user's account_balances rows. Balances are for observability
// only: the risk gate evaluates the paper portfolio. One user's failure is
// recorded on their credentials (last_error) and never stops the others; their
// last known balances are kept.
func NewHandler(db *sql.DB, cipher *credentials.Cipher, openAccount AccountFactory, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{db: db, queries: generated.New(db), cipher: cipher, openAccount: openAccount, logger: logger}
}

func (h *handler) Handle(ctx context.Context, _ Command) (Result, error) {
	creds, err := h.queries.GetExchangeCredentials(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("syncportfolio: querying exchange credentials: %w", err)
	}

	var result Result
	for _, c := range creds {
		synced, err := h.syncUser(ctx, c)
		now := time.Now().UTC()
		if err != nil {
			h.logger.WarnContext(ctx, "syncportfolio: syncing user failed",
				slog.String("user_id", c.UserId), slog.Any("error", err))
			if err := h.queries.MarkCredentialsFailed(ctx, generated.MarkCredentialsFailedParams{
				UserId: c.UserId, LastError: sql.NullString{String: failureReason(err), Valid: true},
			}); err != nil {
				return result, fmt.Errorf("syncportfolio: recording failure for %s: %w", c.UserId, err)
			}
			result.UsersFailed++
			continue
		}
		if err := h.queries.MarkCredentialsUsed(ctx, generated.MarkCredentialsUsedParams{
			UserId: c.UserId, LastUsedAt: sql.NullTime{Time: now, Valid: true},
		}); err != nil {
			return result, fmt.Errorf("syncportfolio: recording success for %s: %w", c.UserId, err)
		}
		result.UsersSynced++
		result.BalancesSynced += synced
	}

	h.logger.InfoContext(ctx, "portfolio_synced",
		slog.Int("users_synced", result.UsersSynced),
		slog.Int("users_failed", result.UsersFailed),
		slog.Int("balances_synced", result.BalancesSynced),
	)
	return result, nil
}

// syncUser fetches one user's balances and replaces their rows in one transaction.
func (h *handler) syncUser(ctx context.Context, c generated.GetExchangeCredentialsRow) (int, error) {
	keys, err := h.cipher.OpenKeys(credentials.SealedKeys{
		APIKey: c.ApiKeyEnc, APISecret: c.ApiSecretEnc, Passphrase: c.PassphraseEnc, KeyVersion: int(c.KeyVersion),
	})
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	account := h.openAccount(keys)
	balances, err := account.GetBalances(ctx)
	if err != nil {
		return 0, fmt.Errorf("%w: fetching balances: %w", errExchange, err)
	}

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := h.queries.WithTx(tx)

	if err := q.DeleteAccountBalancesForUser(ctx, c.UserId); err != nil {
		return 0, fmt.Errorf("clearing balances: %w", err)
	}
	now := time.Now().UTC()
	for _, b := range balances {
		if err := q.InsertAccountBalance(ctx, generated.InsertAccountBalanceParams{
			Id: uuid.NewString(), UserId: c.UserId, Asset: b.Asset,
			Total: b.Total, Available: b.Available, Locked: b.Locked, UpdatedAt: now,
		}); err != nil {
			return 0, fmt.Errorf("inserting balance for %s: %w", b.Asset, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing: %w", err)
	}

	// Open orders are logged for observability only: their locked funds already
	// show in the balances.
	if orders, err := account.GetOpenOrders(ctx); err != nil {
		h.logger.WarnContext(ctx, "syncportfolio: fetching open orders, skipping",
			slog.String("user_id", c.UserId), slog.Any("error", err))
	} else {
		h.logger.InfoContext(ctx, "balances_synced",
			slog.String("user_id", c.UserId),
			slog.Int("balances", len(balances)),
			slog.Int("open_orders", len(orders)),
		)
	}
	return len(balances), nil
}
