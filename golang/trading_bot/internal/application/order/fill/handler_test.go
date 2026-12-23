package orderfill_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderfill "trading_bot/internal/application/order/fill"
	"trading_bot/internal/marketdata"
	"trading_bot/tests/testutil"
)

var orderCreatedAt = time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC)

func candle(openTime time.Time, low, high float64) marketdata.Candle {
	return marketdata.Candle{
		Symbol: "BTCUSDT", Timeframe: "15min",
		OpenTime: openTime, CloseTime: openTime.Add(15 * time.Minute),
		Open: (low + high) / 2, High: high, Low: low, Close: (low + high) / 2,
		IsClosed: true,
	}
}

func seedOpenOrder(t *testing.T, db *sql.DB, side string, price, quantity float64) string {
	t.Helper()
	candidateId := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Side: side, EntryPrice: price})
	decisionId := testutil.SeedDecision(t, db, candidateId, "APPROVE", price*quantity)
	return testutil.SeedOrder(t, db, testutil.OrderSeed{
		CandidateId: candidateId, RiskDecisionId: decisionId, Side: side,
		Quantity: quantity, FillPrice: price, CreatedAt: orderCreatedAt,
	})
}

func runFill(t *testing.T, db *sql.DB, candles ...marketdata.Candle) {
	t.Helper()
	h := orderfill.NewHandler(db, testutil.StaticCandles{Candles: candles}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := h.Handle(context.Background(), orderfill.Command{})
	require.NoError(t, err)
}

func orderStatus(t *testing.T, db *sql.DB, orderId string) string {
	t.Helper()
	var status string
	require.NoError(t, db.QueryRow(`SELECT status FROM paper_orders WHERE id = $1`, orderId).Scan(&status))
	return status
}

func TestHandle_BuyPriceCrossed_FillsOrderAndOpensPosition(t *testing.T) {
	db := testutil.Postgres(t)
	orderId := seedOpenOrder(t, db, "BUY", 100, 2)

	runFill(t, db, candle(orderCreatedAt.Add(15*time.Minute), 95, 105)) // Low 95 ≤ 100

	assert.Equal(t, "FILLED", orderStatus(t, db, orderId))

	var fillQty, fillPrice float64
	require.NoError(t, db.QueryRow(`SELECT quantity, price FROM paper_fills WHERE paper_order_id = $1`, orderId).
		Scan(&fillQty, &fillPrice))
	assert.Equal(t, 2.0, fillQty)
	assert.Equal(t, 100.0, fillPrice, "fill price is the order's price, not the candle's")

	var posQty float64
	require.NoError(t, db.QueryRow(`SELECT quantity FROM positions WHERE symbol = 'BTCUSDT'`).Scan(&posQty))
	assert.Equal(t, 2.0, posQty)
}

func TestHandle_BuyPriceNotCrossed_OrderStaysOpen(t *testing.T) {
	db := testutil.Postgres(t)
	orderId := seedOpenOrder(t, db, "BUY", 100, 2)

	runFill(t, db, candle(orderCreatedAt.Add(15*time.Minute), 101, 110)) // Low 101 > 100

	assert.Equal(t, "OPEN", orderStatus(t, db, orderId))
	assert.Equal(t, 0, testutil.CountRows(t, db, "paper_fills"))
	assert.Equal(t, 0, testutil.CountRows(t, db, "positions"))
}

func TestHandle_CandleBeforeOrderCreation_IsIgnored(t *testing.T) {
	db := testutil.Postgres(t)
	orderId := seedOpenOrder(t, db, "BUY", 100, 2)

	runFill(t, db, candle(orderCreatedAt.Add(-15*time.Minute), 90, 105)) // would cross, but predates the order

	assert.Equal(t, "OPEN", orderStatus(t, db, orderId))
}

func TestHandle_CandleSourceError_LeavesOrderOpen(t *testing.T) {
	db := testutil.Postgres(t)
	orderId := seedOpenOrder(t, db, "BUY", 100, 2)

	h := orderfill.NewHandler(db, testutil.StaticCandles{Err: assert.AnError}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := h.Handle(context.Background(), orderfill.Command{})

	require.NoError(t, err, "per-order errors are logged, not returned")
	assert.Equal(t, "OPEN", orderStatus(t, db, orderId))
}

// Bug 2: each fill used to overwrite the symbol's single position row.
func TestHandle_TwoBuyFillsOnSymbol_CreateTwoLots(t *testing.T) {
	db := testutil.Postgres(t)
	first := seedOpenOrder(t, db, "BUY", 100, 2)
	second := seedOpenOrder(t, db, "BUY", 100, 3)

	runFill(t, db, candle(orderCreatedAt.Add(15*time.Minute), 95, 105))

	assert.Equal(t, 2, testutil.CountRows(t, db, "positions"))
	assert.Equal(t, 2.0, lotQuantity(t, db, first))
	assert.Equal(t, 3.0, lotQuantity(t, db, second))
}

func lotQuantity(t *testing.T, db *sql.DB, orderId string) float64 {
	t.Helper()
	var qty float64
	require.NoError(t, db.QueryRow(`SELECT quantity FROM positions WHERE paper_order_id = $1`, orderId).Scan(&qty))
	return qty
}
