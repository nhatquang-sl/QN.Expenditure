package orderclose

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"trading_bot/internal/database/generated"
	"trading_bot/internal/marketdata"

	app "qn.expenditure/shared/app"
)

// Command carries the Id of a FILLED paper order to close.
type Command struct {
	PaperOrderId string
}

// Result reports the net PnL of the closed trade.
type Result struct {
	NetPnL float64
}

var (
	// ErrOrderNotFound means no paper order has the given Id (HTTP 404).
	ErrOrderNotFound = errors.New("paper order not found")
	// ErrOrderNotClosable means the order exists but is not FILLED: it is still
	// OPEN, or already CLOSED (HTTP 409).
	ErrOrderNotClosable = errors.New("paper order is not closable")
)

const closeCandleTimeframe = "15min"

// closeReasonManual marks an outcome closed through POST /orders/{id}/close.
const closeReasonManual = "MANUAL"

// CandleSource supplies closed candles, oldest-first. Satisfied by *kucoin.Service.
type CandleSource interface {
	GetClosedCandles(ctx context.Context, symbol, timeframe string, limit int) ([]marketdata.Candle, error)
}

type handler struct {
	db      *sql.DB
	queries *generated.Queries
	candles CandleSource
	logger  *slog.Logger
}

// NewHandler returns a Handler that closes a FILLED paper order: it fetches the
// current exit price, then in one transaction moves the order FILLED → CLOSED,
// writes a TradeOutcome, and closes the order's lot. An order closes exactly once.
func NewHandler(db *sql.DB, candles CandleSource, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{db: db, queries: generated.New(db), candles: candles, logger: logger}
}

func (h *handler) Handle(ctx context.Context, cmd Command) (Result, error) {
	// 1. Fetch the order; fail fast before the network call if it cannot be closed.
	order, err := h.queries.GetPaperOrder(ctx, cmd.PaperOrderId)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, fmt.Errorf("order/close: %s: %w", cmd.PaperOrderId, ErrOrderNotFound)
	}
	if err != nil {
		return Result{}, fmt.Errorf("order/close: fetching paper order %s: %w", cmd.PaperOrderId, err)
	}
	if order.Status != "FILLED" {
		return Result{}, fmt.Errorf("order/close: %s is %s: %w", order.Id, order.Status, ErrOrderNotClosable)
	}

	// 2. Fetch the fill record for entry price and quantity.
	fill, err := h.queries.GetPaperFillByOrderId(ctx, order.Id)
	if err != nil {
		return Result{}, fmt.Errorf("order/close: fetching paper fill for order %s: %w", order.Id, err)
	}

	// 3. Fetch the current exit price (latest 15min close). Kept outside the
	// transaction so no connection is held across a network call.
	candles, err := h.candles.GetClosedCandles(ctx, order.Symbol, closeCandleTimeframe, 1)
	if err != nil {
		return Result{}, fmt.Errorf("order/close: fetching current price for %s: %w", order.Symbol, err)
	}
	if len(candles) == 0 {
		return Result{}, fmt.Errorf("order/close: no candles returned for %s", order.Symbol)
	}
	exitPrice := candles[len(candles)-1].Close

	// 4. Compute PnL.
	entryPrice := fill.Price
	quantity := fill.Quantity
	grossPnL := computeGrossPnL(order.Side, entryPrice, exitPrice, quantity)
	netPnL := grossPnL // fees = 0 in Week 3–4

	// 5. Claim, journal and close atomically.
	now := time.Now().UTC()
	if err := h.closeInTx(ctx, order, fill, exitPrice, grossPnL, netPnL, now); err != nil {
		return Result{}, err
	}

	h.logger.InfoContext(ctx, "trade_outcome_created",
		slog.String("candidate_id", order.CandidateId),
		slog.String("order_id", order.Id),
		slog.String("symbol", order.Symbol),
		slog.String("side", order.Side),
		slog.String("close_reason", closeReasonManual),
		slog.Float64("entry_price", entryPrice),
		slog.Float64("exit_price", exitPrice),
		slog.Float64("net_pnl", netPnL),
	)

	return Result{NetPnL: netPnL}, nil
}

// closeInTx moves the order FILLED → CLOSED, inserts the outcome and closes the
// lot in one transaction. The conditional claim serialises concurrent closes:
// only one caller affects the row, every other caller gets ErrOrderNotClosable.
func (h *handler) closeInTx(
	ctx context.Context,
	order generated.PaperOrder,
	fill generated.PaperFill,
	exitPrice, grossPnL, netPnL float64,
	now time.Time,
) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("order/close: beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := h.queries.WithTx(tx)

	claimed, err := q.ClaimFilledOrder(ctx, generated.ClaimFilledOrderParams{Id: order.Id, UpdatedAt: now})
	if err != nil {
		return fmt.Errorf("order/close: claiming order %s: %w", order.Id, err)
	}
	if claimed == 0 {
		return fmt.Errorf("order/close: %s was closed concurrently: %w", order.Id, ErrOrderNotClosable)
	}

	if err := q.InsertTradeOutcome(ctx, generated.InsertTradeOutcomeParams{
		Id:          newUUID(),
		CandidateId: order.CandidateId,
		PaperFillId: fill.Id,
		EntryPrice:  fill.Price,
		ExitPrice:   exitPrice,
		Quantity:    fill.Quantity,
		GrossPnl:    grossPnL,
		NetPnl:      netPnL,
		ClosedAt:    now,
		CloseReason: closeReasonManual,
	}); err != nil {
		return fmt.Errorf("order/close: inserting trade outcome: %w", err)
	}

	if err := q.ClosePositionByOrderId(ctx, generated.ClosePositionByOrderIdParams{
		PaperOrderId: order.Id,
		ClosedAt:     now,
	}); err != nil {
		return fmt.Errorf("order/close: closing position for order %s: %w", order.Id, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("order/close: committing: %w", err)
	}
	return nil
}

// computeGrossPnL calculates directional PnL.
// BUY: profit when ExitPrice > EntryPrice.
// SELL: profit when ExitPrice < EntryPrice.
func computeGrossPnL(side string, entryPrice, exitPrice, quantity float64) float64 {
	switch strings.ToUpper(side) {
	case "SELL":
		return (entryPrice - exitPrice) * quantity
	default: // BUY
		return (exitPrice - entryPrice) * quantity
	}
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
