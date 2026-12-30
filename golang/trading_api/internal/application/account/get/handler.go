package accountget

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"trading_api/internal/database/generated"

	app "qn.expenditure/shared/app"
)

// Command asks for the caller's trading account.
type Command struct {
	UserId string
}

// Result is the caller's account settings.
type Result struct {
	StartingCashUsdt float64
	TradingEnabled   bool
}

// ErrAccountNotSetUp means the caller has no trading account yet.
var ErrAccountNotSetUp = errors.New("account not set up")

type handler struct {
	queries *generated.Queries
}

// NewHandler returns a Handler that reads the caller's trading account.
func NewHandler(db *sql.DB) app.Handler[Command, Result] {
	return &handler{queries: generated.New(db)}
}

func (h *handler) Handle(ctx context.Context, cmd Command) (Result, error) {
	acct, err := h.queries.GetTradingAccount(ctx, cmd.UserId)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, ErrAccountNotSetUp
	}
	if err != nil {
		return Result{}, fmt.Errorf("account/get: %w", err)
	}
	return Result{StartingCashUsdt: acct.StartingCashUsdt, TradingEnabled: acct.TradingEnabled}, nil
}
