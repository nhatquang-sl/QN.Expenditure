package positionmark

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"trading_bot/internal/database/generated"
	"trading_bot/internal/marketdata"

	app "qn.expenditure/shared/app"
)

// Command is empty: this handler marks every open lot.
type Command struct{}

// Result reports how many symbols were marked.
type Result struct {
	SymbolsMarked int
}

const markTimeframe = "15min"

// CandleSource supplies closed candles, oldest-first. Satisfied by *kucoin.Service.
type CandleSource interface {
	GetClosedCandles(ctx context.Context, symbol, timeframe string, limit int) ([]marketdata.Candle, error)
}

// Queries is the subset of generated.Queries this handler uses.
type Queries interface {
	GetOpenLotSymbols(ctx context.Context) ([]string, error)
	UpdatePositionMark(ctx context.Context, arg generated.UpdatePositionMarkParams) error
}

type handler struct {
	queries Queries
	candles CandleSource
	logger  *slog.Logger
}

// NewHandler returns a Handler that marks open lots to market: it sets each
// lot's current_price to the latest closed 15min candle and recomputes its
// unrealised PnL, with one candle fetch per symbol. The risk gate reads these
// prices for exposure.
func NewHandler(queries Queries, candles CandleSource, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{queries: queries, candles: candles, logger: logger}
}

func (h *handler) Handle(ctx context.Context, _ Command) (Result, error) {
	symbols, err := h.queries.GetOpenLotSymbols(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("position/mark: querying open lot symbols: %w", err)
	}

	marked := 0
	for _, symbol := range symbols {
		if err := h.mark(ctx, symbol); err != nil {
			h.logger.ErrorContext(ctx, "position/mark: marking symbol",
				slog.String("symbol", symbol),
				slog.Any("error", err),
			)
			continue
		}
		marked++
	}
	return Result{SymbolsMarked: marked}, nil
}

func (h *handler) mark(ctx context.Context, symbol string) error {
	candles, err := h.candles.GetClosedCandles(ctx, symbol, markTimeframe, 1)
	if err != nil {
		return fmt.Errorf("fetching latest candle: %w", err)
	}
	if len(candles) == 0 {
		return fmt.Errorf("no candles returned")
	}
	price := candles[len(candles)-1].Close
	return h.queries.UpdatePositionMark(ctx, generated.UpdatePositionMarkParams{
		Symbol:       symbol,
		CurrentPrice: price,
		UpdatedAt:    time.Now().UTC(),
	})
}
