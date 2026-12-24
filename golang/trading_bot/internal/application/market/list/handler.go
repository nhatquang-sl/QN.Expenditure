package marketlist

import (
	"context"
	"fmt"
	"log/slog"

	"trading_bot/internal/database/generated"

	app "qn.expenditure/shared/app"
)

// Command is empty: the handler lists every market worth scanning this tick.
type Command struct{}

// Market is one symbol and timeframe to scan for candidate trades.
type Market struct {
	Symbol    string
	Timeframe string
}

// Result lists the markets, ordered by symbol then timeframe.
type Result struct {
	Markets []Market
}

// Queries is the subset of generated.Queries this handler uses.
type Queries interface {
	GetSubscribedMarkets(ctx context.Context) ([]generated.GetSubscribedMarketsRow, error)
}

type handler struct {
	queries Queries
	logger  *slog.Logger
}

// NewHandler returns a Handler that lists each symbol × timeframe at least one
// user with trading enabled subscribes to, once however many users share it.
// candidatetrade/find scans each of them once per tick.
func NewHandler(queries Queries, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{queries: queries, logger: logger}
}

func (h *handler) Handle(ctx context.Context, _ Command) (Result, error) {
	rows, err := h.queries.GetSubscribedMarkets(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("market/list: querying subscribed markets: %w", err)
	}
	markets := make([]Market, len(rows))
	for i, r := range rows {
		markets[i] = Market{Symbol: r.Symbol, Timeframe: r.Timeframe}
	}
	return Result{Markets: markets}, nil
}
