package orderclose

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"trading_bot/internal/database/generated"
	"trading_bot/internal/marketdata"

	app "qn.expenditure/shared/app"
)

// Command carries the Id of a FILLED paper order to close and the user asking.
// CloseRequestId, when set, is the close request this close fulfils: it is
// marked DONE in the same transaction.
type Command struct {
	PaperOrderId   string
	UserId         string
	CloseRequestId string
}

// Result reports the net PnL of the closed trade.
type Result struct {
	NetPnL float64
}

var (
	// ErrOrderNotFound means the user has no paper order with the given Id: it
	// does not exist or belongs to someone else, and the two look the same.
	ErrOrderNotFound = errors.New("paper order not found")
	// ErrOrderNotClosable means the order exists but is not a FILLED BUY: it is
	// still OPEN, already CLOSED, or a SELL.
	ErrOrderNotClosable = errors.New("paper order is not closable")
	// ErrCloseRequestNotPending means the close request was already settled, so
	// the close was rolled back.
	ErrCloseRequestNotPending = errors.New("close request is not pending")
)

const closeCandleTimeframe = "15min"

// closeReasonManual marks an outcome closed at the user's request.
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
	order, err := h.queries.GetPaperOrder(ctx, generated.GetPaperOrderParams{Id: cmd.PaperOrderId, UserId: cmd.UserId})
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, fmt.Errorf("order/close: %s: %w", cmd.PaperOrderId, ErrOrderNotFound)
	}
	if err != nil {
		return Result{}, fmt.Errorf("order/close: fetching paper order %s: %w", cmd.PaperOrderId, err)
	}
	if order.Side != "BUY" {
		return Result{}, fmt.Errorf("order/close: %s is a %s order, only BUY lots close: %w", order.Id, order.Side, ErrOrderNotClosable)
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
	ex := newExit(fill, candles[len(candles)-1].Close, time.Now().UTC())

	// 4. Claim, journal and close atomically.
	if err := h.closeInTx(ctx, cmd.CloseRequestId, order, fill, ex); err != nil {
		return Result{}, err
	}

	h.logger.InfoContext(ctx, "trade_outcome_created",
		slog.String("candidate_id", order.CandidateId),
		slog.String("order_id", order.Id),
		slog.String("symbol", order.Symbol),
		slog.String("side", order.Side),
		slog.String("close_reason", closeReasonManual),
		slog.Float64("entry_price", fill.Price),
		slog.Float64("exit_price", ex.price),
		slog.Float64("net_pnl", ex.netPnL),
	)

	return Result{NetPnL: ex.netPnL}, nil
}

// exit is the price a lot closes at, the PnL it realises and when.
type exit struct {
	price    float64
	grossPnL float64
	netPnL   float64
	at       time.Time
}

func newExit(fill generated.GetPaperFillByOrderIdRow, price float64, at time.Time) exit {
	gross := (price - fill.Price) * fill.Quantity // long only
	return exit{price: price, grossPnL: gross, netPnL: gross /* fees = 0 in Week 3–4 */, at: at}
}

// closeInTx moves the order FILLED → CLOSED, inserts the outcome, closes the lot
// and completes the close request (if any) in one transaction. The conditional
// claim serialises concurrent closes: only one caller affects the row, every
// other caller gets ErrOrderNotClosable.
func (h *handler) closeInTx(
	ctx context.Context,
	closeRequestId string,
	order generated.PaperOrder,
	fill generated.GetPaperFillByOrderIdRow,
	ex exit,
) error {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("order/close: beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := h.queries.WithTx(tx)

	claimed, err := q.ClaimFilledOrder(ctx, generated.ClaimFilledOrderParams{Id: order.Id, UpdatedAt: ex.at})
	if err != nil {
		return fmt.Errorf("order/close: claiming order %s: %w", order.Id, err)
	}
	if claimed == 0 {
		return fmt.Errorf("order/close: %s was closed concurrently: %w", order.Id, ErrOrderNotClosable)
	}

	if err := q.InsertTradeOutcome(ctx, generated.InsertTradeOutcomeParams{
		Id:          uuid.NewString(),
		UserId:      order.UserId,
		CandidateId: order.CandidateId,
		PaperFillId: fill.Id,
		EntryPrice:  fill.Price,
		ExitPrice:   ex.price,
		Quantity:    fill.Quantity,
		GrossPnl:    ex.grossPnL,
		NetPnl:      ex.netPnL,
		ClosedAt:    ex.at,
		CloseReason: closeReasonManual,
	}); err != nil {
		return fmt.Errorf("order/close: inserting trade outcome: %w", err)
	}

	if err := q.ClosePositionByOrderId(ctx, generated.ClosePositionByOrderIdParams{
		PaperOrderId: order.Id,
		ClosedAt:     ex.at,
	}); err != nil {
		return fmt.Errorf("order/close: closing position for order %s: %w", order.Id, err)
	}

	if closeRequestId != "" {
		completed, err := q.CompleteCloseRequest(ctx, generated.CompleteCloseRequestParams{
			Id:          closeRequestId,
			NetPnl:      sql.NullFloat64{Float64: ex.netPnL, Valid: true},
			ProcessedAt: sql.NullTime{Time: ex.at, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("order/close: completing close request %s: %w", closeRequestId, err)
		}
		if completed == 0 {
			return fmt.Errorf("order/close: close request %s: %w", closeRequestId, ErrCloseRequestNotPending)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("order/close: committing: %w", err)
	}
	return nil
}
