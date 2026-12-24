package closerequestprocess_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	closerequestprocess "trading_bot/internal/application/closerequest/process"
	orderclose "trading_bot/internal/application/order/close"
	"trading_bot/internal/database/generated"
	"trading_bot/internal/marketdata"
	"trading_bot/tests/testutil"
)

func newHandler(db *sql.DB, candles testutil.StaticCandles) interface {
	Handle(context.Context, closerequestprocess.Command) (closerequestprocess.Result, error)
} {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return closerequestprocess.NewHandler(generated.New(db), orderclose.NewHandler(db, candles, logger), logger)
}

func priceAt(closePrice float64) testutil.StaticCandles {
	open := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	return testutil.StaticCandles{Candles: []marketdata.Candle{{
		Symbol: "BTCUSDT", Timeframe: "15min", OpenTime: open, CloseTime: open.Add(15 * time.Minute),
		Open: closePrice, High: closePrice, Low: closePrice, Close: closePrice, IsClosed: true,
	}}}
}

type request struct {
	status      string
	netPnl      sql.NullFloat64
	reason      sql.NullString
	processedAt sql.NullTime
}

func requestFor(t *testing.T, db *sql.DB, id string) request {
	t.Helper()
	var r request
	require.NoError(t, db.QueryRow(`SELECT status, net_pnl, error, processed_at FROM close_requests WHERE id = $1`, id).
		Scan(&r.status, &r.netPnl, &r.reason, &r.processedAt))
	return r
}

func TestHandle_OwnOpenLot_ClosesItAndCompletesTheRequest(t *testing.T) {
	db := testutil.Postgres(t)
	lot := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	id := testutil.SeedCloseRequest(t, db, testutil.DefaultUserId, lot.OrderId)

	result, err := newHandler(db, priceAt(110)).Handle(context.Background(), closerequestprocess.Command{})

	require.NoError(t, err)
	assert.Equal(t, closerequestprocess.Result{Done: 1}, result)
	r := requestFor(t, db, id)
	assert.Equal(t, "DONE", r.status)
	assert.InDelta(t, 20.0, r.netPnl.Float64, 1e-9, "(110 - 100) × 2")
	assert.True(t, r.processedAt.Valid)
	assert.Equal(t, 1, testutil.CountRows(t, db, "trade_outcomes"))
}

func TestHandle_AnotherUsersLot_FailsAsNotFound(t *testing.T) {
	db := testutil.Postgres(t)
	lot := testutil.SeedFilledBuyForUser(t, db, "user-b", "BTCUSDT", 2, 100)
	id := testutil.SeedCloseRequest(t, db, testutil.DefaultUserId, lot.OrderId)

	result, err := newHandler(db, priceAt(110)).Handle(context.Background(), closerequestprocess.Command{})

	require.NoError(t, err)
	assert.Equal(t, closerequestprocess.Result{Failed: 1}, result)
	r := requestFor(t, db, id)
	assert.Equal(t, "FAILED", r.status)
	assert.Equal(t, "position not found", r.reason.String)
	assert.Equal(t, 0, testutil.CountRows(t, db, "trade_outcomes"))
}

func TestHandle_LotAlreadyClosed_FailsAsNotOpen(t *testing.T) {
	db := testutil.Postgres(t)
	lot := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	testutil.SeedOutcome(t, db, lot, 0, time.Now().UTC())
	id := testutil.SeedCloseRequest(t, db, testutil.DefaultUserId, lot.OrderId)

	_, err := newHandler(db, priceAt(110)).Handle(context.Background(), closerequestprocess.Command{})

	require.NoError(t, err)
	r := requestFor(t, db, id)
	assert.Equal(t, "FAILED", r.status)
	assert.Equal(t, "position is not open", r.reason.String)
}

// An order that never filled has no lot to close; the reason must not claim it
// was closed.
func TestHandle_UnfilledOrder_FailsAsNotOpen(t *testing.T) {
	db := testutil.Postgres(t)
	orderId := testutil.SeedOpenBuyForUser(t, db, testutil.DefaultUserId, "BTCUSDT", 2, 100)
	id := testutil.SeedCloseRequest(t, db, testutil.DefaultUserId, orderId)

	result, err := newHandler(db, priceAt(110)).Handle(context.Background(), closerequestprocess.Command{})

	require.NoError(t, err)
	assert.Equal(t, closerequestprocess.Result{Failed: 1}, result)
	r := requestFor(t, db, id)
	assert.Equal(t, "FAILED", r.status)
	assert.Equal(t, "position is not open", r.reason.String)
}

// A failure that may pass (here, no price from KuCoin) leaves the request for
// the next tick.
func TestHandle_TransientError_LeavesTheRequestPending(t *testing.T) {
	db := testutil.Postgres(t)
	lot := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	id := testutil.SeedCloseRequest(t, db, testutil.DefaultUserId, lot.OrderId)

	result, err := newHandler(db, testutil.StaticCandles{Err: errors.New("kucoin unavailable")}).
		Handle(context.Background(), closerequestprocess.Command{})

	require.NoError(t, err)
	assert.Equal(t, closerequestprocess.Result{}, result)
	r := requestFor(t, db, id)
	assert.Equal(t, "PENDING", r.status)
	assert.False(t, r.processedAt.Valid)
}
