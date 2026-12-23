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

func TestHandle_RunTwice_FillsOnce(t *testing.T) {
	db := testutil.Postgres(t)
	orderId := seedOpenOrder(t, db, "BUY", 100, 2)
	crossed := candle(orderCreatedAt.Add(15*time.Minute), 95, 105)

	runFill(t, db, crossed)
	runFill(t, db, crossed)

	assert.Equal(t, "FILLED", orderStatus(t, db, orderId))
	assert.Equal(t, 1, testutil.CountRows(t, db, "paper_fills"))
	assert.Equal(t, 1, testutil.CountRows(t, db, "positions"))
}

// Bug 5: the order was marked FILLED before the fill and position were written,
// so a failure in between stranded a FILLED order with no fill and no lot.
func TestHandle_PositionInsertFails_OrderStaysOpenWithNoFill(t *testing.T) {
	db := testutil.Postgres(t)
	orderId := seedOpenOrder(t, db, "BUY", 100, 2)
	failPositionInserts(t, db)

	runFill(t, db, candle(orderCreatedAt.Add(15*time.Minute), 95, 105))

	assert.Equal(t, "OPEN", orderStatus(t, db, orderId), "the claim rolls back with the failed insert")
	assert.Equal(t, 0, testutil.CountRows(t, db, "paper_fills"))
}

func TestHandle_ManyOrdersOnSymbol_FetchesCandlesOnce(t *testing.T) {
	db := testutil.Postgres(t)
	for range 3 {
		seedOpenOrder(t, db, "BUY", 100, 1)
	}
	src := &countingCandles{inner: testutil.StaticCandles{Candles: []marketdata.Candle{
		candle(orderCreatedAt.Add(15*time.Minute), 95, 105),
	}}}

	h := orderfill.NewHandler(db, src, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := h.Handle(context.Background(), orderfill.Command{})
	require.NoError(t, err)

	assert.Equal(t, 1, src.calls)
	assert.Equal(t, 3, testutil.CountRows(t, db, "paper_fills"))
}

type countingCandles struct {
	inner testutil.StaticCandles
	calls int
}

func (c *countingCandles) GetClosedCandles(ctx context.Context, symbol, timeframe string, limit int) ([]marketdata.Candle, error) {
	c.calls++
	return c.inner.GetClosedCandles(ctx, symbol, timeframe, limit)
}

// failPositionInserts installs a trigger that makes every positions INSERT fail
// until the test ends.
func failPositionInserts(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.Exec(`
		CREATE FUNCTION fail_position_insert() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'simulated failure'; END $$;
		CREATE TRIGGER fail_position_insert BEFORE INSERT ON positions
		FOR EACH ROW EXECUTE FUNCTION fail_position_insert();`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec(`DROP TRIGGER fail_position_insert ON positions; DROP FUNCTION fail_position_insert();`)
		require.NoError(t, err)
	})
}

func TestHandle_SellFilled_ClosesEveryLotWithOneOutcomeEach(t *testing.T) {
	db := testutil.Postgres(t)
	lotA := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	lotB := testutil.SeedFilledBuy(t, db, "BTCUSDT", 3, 90)
	other := testutil.SeedFilledBuy(t, db, "ETHUSDT", 1, 50)
	sellId := seedOpenOrder(t, db, "SELL", 110, 5)

	runFill(t, db, candle(orderCreatedAt.Add(15*time.Minute), 105, 112)) // High 112 ≥ 110

	assert.Equal(t, "FILLED", orderStatus(t, db, sellId))
	assert.Equal(t, "CLOSED", orderStatus(t, db, lotA.OrderId))
	assert.Equal(t, "CLOSED", orderStatus(t, db, lotB.OrderId))
	assert.Equal(t, "FILLED", orderStatus(t, db, other.OrderId), "other symbol untouched")

	rows, err := db.Query(`
		SELECT candidate_id, paper_fill_id, entry_price, exit_price, quantity, net_pnl, close_reason, exit_paper_order_id
		FROM trade_outcomes ORDER BY entry_price DESC`)
	require.NoError(t, err)
	defer rows.Close()
	type outcome struct {
		candidateId, fillId, reason, exitOrderId string
		entry, exit, qty, net                    float64
	}
	var got []outcome
	for rows.Next() {
		var o outcome
		require.NoError(t, rows.Scan(&o.candidateId, &o.fillId, &o.entry, &o.exit, &o.qty, &o.net, &o.reason, &o.exitOrderId))
		got = append(got, o)
	}
	require.Len(t, got, 2)
	assert.Equal(t, outcome{lotA.CandidateId, lotA.FillId, "SELL_SIGNAL", sellId, 100, 110, 2, 20}, got[0])
	assert.Equal(t, outcome{lotB.CandidateId, lotB.FillId, "SELL_SIGNAL", sellId, 90, 110, 3, 60}, got[1])

	assert.Equal(t, 3, testutil.CountRows(t, db, "positions"), "a SELL fill opens no lot")
	assert.True(t, lotClosed(t, db, lotA.OrderId))
	assert.True(t, lotClosed(t, db, lotB.OrderId))
	assert.False(t, lotClosed(t, db, other.OrderId))
}

func lotClosed(t *testing.T, db *sql.DB, orderId string) bool {
	t.Helper()
	var closedAt sql.NullTime
	require.NoError(t, db.QueryRow(`SELECT closed_at FROM positions WHERE paper_order_id = $1`, orderId).Scan(&closedAt))
	return closedAt.Valid
}
