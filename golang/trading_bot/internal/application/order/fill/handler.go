package orderfill

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"trading_bot/internal/database/generated"
	"trading_bot/internal/marketdata"

	app "qn.expenditure/shared/app"
)

// Command is empty — this handler operates on all OPEN paper orders.
type Command struct{}

// Result is empty — filling is a side effect.
type Result struct{}

const fillTimeframe = "15min"
const fillCandleLimit = 200

// closeReasonSellSignal marks outcomes closed by a filled SELL order.
const closeReasonSellSignal = "SELL_SIGNAL"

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

// NewHandler returns a Handler that checks OPEN paper orders against 15-minute
// market data and fills any whose price has been crossed.
//
// A BUY fill opens one lot. A SELL fill closes every open lot on the symbol at
// the SELL price, writing one TradeOutcome per lot (spot only: SELL never opens
// a short).
func NewHandler(db *sql.DB, candles CandleSource, logger *slog.Logger) app.Handler[Command, Result] {
	return &handler{db: db, queries: generated.New(db), candles: candles, logger: logger}
}

func (h *handler) Handle(ctx context.Context, _ Command) (Result, error) {
	orders, err := h.queries.GetOpenPaperOrders(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("order/fill: querying open orders: %w", err)
	}

	// Fetch candles once per symbol, not once per order.
	bySymbol := make(map[string][]generated.GetOpenPaperOrdersRow)
	var symbols []string
	for _, o := range orders {
		if _, seen := bySymbol[o.Symbol]; !seen {
			symbols = append(symbols, o.Symbol)
		}
		bySymbol[o.Symbol] = append(bySymbol[o.Symbol], o)
	}

	for _, symbol := range symbols {
		candles, err := h.candles.GetClosedCandles(ctx, symbol, fillTimeframe, fillCandleLimit)
		if err != nil {
			h.logger.ErrorContext(ctx, "order/fill: fetching candles",
				slog.String("symbol", symbol),
				slog.Any("error", err),
			)
			continue
		}
		for _, order := range bySymbol[symbol] {
			if err := h.tryFill(ctx, order, candles); err != nil {
				h.logger.ErrorContext(ctx, "order/fill: error processing order",
					slog.String("order_id", order.Id),
					slog.String("symbol", order.Symbol),
					slog.Any("error", err),
				)
			}
		}
	}

	return Result{}, nil
}

func (h *handler) tryFill(ctx context.Context, order generated.GetOpenPaperOrdersRow, candles []marketdata.Candle) error {
	if !crossed(order, candles) {
		return nil
	}

	filled, closed, err := h.fillInTx(ctx, order, time.Now().UTC())
	if err != nil {
		return err
	}
	if !filled {
		return nil // another run claimed it first
	}

	h.logger.InfoContext(ctx, "paper_order_filled",
		slog.String("candidate_id", order.CandidateId),
		slog.String("order_id", order.Id),
		slog.String("symbol", order.Symbol),
		slog.String("side", order.Side),
		slog.Float64("fill_price", order.FillPrice),
		slog.Float64("quantity", order.Quantity),
	)
	for _, c := range closed {
		h.logger.InfoContext(ctx, "trade_outcome_created",
			slog.String("candidate_id", c.lot.CandidateId),
			slog.String("order_id", c.lot.PaperOrderId),
			slog.String("exit_order_id", order.Id),
			slog.String("symbol", order.Symbol),
			slog.String("side", "BUY"),
			slog.String("close_reason", closeReasonSellSignal),
			slog.Float64("entry_price", c.lot.AvgEntryPrice),
			slog.Float64("exit_price", order.FillPrice),
			slog.Float64("net_pnl", c.netPnL),
		)
	}
	return nil
}

// crossed reports whether any candle opened at or after the order's creation
// traded through the order price.
func crossed(order generated.GetOpenPaperOrdersRow, candles []marketdata.Candle) bool {
	for _, c := range candles {
		if c.OpenTime.Before(order.CreatedAt) {
			continue
		}
		if isFilled(order.Side, order.FillPrice, c.Low, c.High) {
			return true
		}
	}
	return false
}

// closedLot is a lot closed by a SELL fill, for logging after commit.
type closedLot struct {
	lot    generated.GetOpenLotsBySymbolRow
	netPnL float64
}

// fillInTx claims the order (OPEN → FILLED), records the fill and applies it in
// one transaction, so a FILLED order always has its fill and its effect: a new
// lot for a BUY, closed lots for a SELL. It returns false when the order was no
// longer OPEN.
func (h *handler) fillInTx(ctx context.Context, order generated.GetOpenPaperOrdersRow, now time.Time) (bool, []closedLot, error) {
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	q := h.queries.WithTx(tx)

	claimed, err := q.ClaimOpenOrder(ctx, generated.ClaimOpenOrderParams{Id: order.Id, UpdatedAt: now})
	if err != nil {
		return false, nil, fmt.Errorf("claiming order: %w", err)
	}
	if claimed == 0 {
		return false, nil, nil
	}

	if err := q.InsertPaperFill(ctx, generated.InsertPaperFillParams{
		Id:           uuid.NewString(),
		UserId:       order.UserId,
		CandidateId:  order.CandidateId,
		PaperOrderId: order.Id,
		Quantity:     order.Quantity,
		Price:        order.FillPrice,
		ExecutedAt:   now,
	}); err != nil {
		return false, nil, fmt.Errorf("inserting paper fill: %w", err)
	}

	var closed []closedLot
	if order.Side == "SELL" {
		closed, err = closeLots(ctx, q, order, now)
	} else {
		err = openLot(ctx, q, order, now)
	}
	if err != nil {
		return false, nil, err
	}

	if err := tx.Commit(); err != nil {
		return false, nil, fmt.Errorf("committing: %w", err)
	}
	return true, closed, nil
}

func openLot(ctx context.Context, q *generated.Queries, order generated.GetOpenPaperOrdersRow, now time.Time) error {
	if err := q.InsertPosition(ctx, generated.InsertPositionParams{
		Id:            uuid.NewString(),
		UserId:        order.UserId,
		CandidateId:   order.CandidateId,
		PaperOrderId:  order.Id,
		Symbol:        order.Symbol,
		Asset:         baseAsset(order.Symbol),
		Quantity:      order.Quantity,
		AvgEntryPrice: order.FillPrice,
		CurrentPrice:  order.FillPrice,
		UnrealizedPnl: 0,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		return fmt.Errorf("inserting position: %w", err)
	}
	return nil
}

// closeLots closes every lot the seller holds open on the SELL's symbol at the
// SELL price. Each lot's BUY order is claimed FILLED → CLOSED first, exactly
// like a manual close, so a lot closed concurrently by a close request is
// skipped, not closed twice.
func closeLots(ctx context.Context, q *generated.Queries, sell generated.GetOpenPaperOrdersRow, now time.Time) ([]closedLot, error) {
	// The seller's lots only: another user's longs are not theirs to sell.
	lots, err := q.GetOpenLotsBySymbol(ctx, generated.GetOpenLotsBySymbolParams{UserId: sell.UserId, Symbol: sell.Symbol})
	if err != nil {
		return nil, fmt.Errorf("fetching open lots: %w", err)
	}

	exitOrderId := sql.NullString{String: sell.Id, Valid: true}
	var closed []closedLot
	for _, lot := range lots {
		claimed, err := q.ClaimFilledOrder(ctx, generated.ClaimFilledOrderParams{Id: lot.PaperOrderId, UpdatedAt: now})
		if err != nil {
			return nil, fmt.Errorf("claiming lot order %s: %w", lot.PaperOrderId, err)
		}
		if claimed == 0 {
			continue
		}

		grossPnL := (sell.FillPrice - lot.AvgEntryPrice) * lot.Quantity
		netPnL := grossPnL // fees = 0 in Week 3–4
		if err := q.InsertTradeOutcome(ctx, generated.InsertTradeOutcomeParams{
			Id:               uuid.NewString(),
			UserId:           sell.UserId,
			CandidateId:      lot.CandidateId,
			PaperFillId:      lot.PaperFillId,
			EntryPrice:       lot.AvgEntryPrice,
			ExitPrice:        sell.FillPrice,
			Quantity:         lot.Quantity,
			GrossPnl:         grossPnL,
			NetPnl:           netPnL,
			ClosedAt:         now,
			CloseReason:      closeReasonSellSignal,
			ExitPaperOrderId: exitOrderId,
		}); err != nil {
			return nil, fmt.Errorf("inserting trade outcome for lot %s: %w", lot.Id, err)
		}

		if err := q.ClosePositionByOrderId(ctx, generated.ClosePositionByOrderIdParams{
			PaperOrderId: lot.PaperOrderId,
			ClosedAt:     now,
		}); err != nil {
			return nil, fmt.Errorf("closing lot %s: %w", lot.Id, err)
		}
		closed = append(closed, closedLot{lot: lot, netPnL: netPnL})
	}
	return closed, nil
}

// isFilled returns true when the candle's price range crosses the fill price.
// BUY: filled when Low ≤ fillPrice (price dipped to or below entry).
// SELL: filled when High ≥ fillPrice (price rose to or above entry).
func isFilled(side string, fillPrice, low, high float64) bool {
	switch strings.ToUpper(side) {
	case "BUY":
		return low <= fillPrice
	case "SELL":
		return high >= fillPrice
	default:
		return false
	}
}

// baseAsset strips the known quote currency suffix from a symbol.
var knownQuotes = []string{"USDT", "USDC", "BTC", "ETH", "BNB"}

func baseAsset(symbol string) string {
	for _, q := range knownQuotes {
		if strings.HasSuffix(symbol, q) {
			return symbol[:len(symbol)-len(q)]
		}
	}
	return symbol
}
