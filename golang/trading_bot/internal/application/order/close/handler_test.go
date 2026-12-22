package orderclose_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderclose "trading_bot/internal/application/order/close"
	"trading_bot/internal/marketdata"
	"trading_bot/tests/testutil"
)

func priceSource(closePrice float64) testutil.StaticCandles {
	open := time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC)
	return testutil.StaticCandles{Candles: []marketdata.Candle{{
		Symbol: "BTCUSDT", Timeframe: "15min", OpenTime: open, CloseTime: open.Add(15 * time.Minute),
		Open: closePrice, High: closePrice, Low: closePrice, Close: closePrice, IsClosed: true,
	}}}
}

func newHandler(db *sql.DB, exitPrice float64) interface {
	Handle(context.Context, orderclose.Command) (orderclose.Result, error)
} {
	return orderclose.NewHandler(db, priceSource(exitPrice), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestHandle_BuyClosedAtProfit_WritesOutcomeAndZeroesPosition(t *testing.T) {
	db := testutil.Postgres(t)
	seed := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)

	result, err := newHandler(db, 110).Handle(context.Background(), orderclose.Command{PaperOrderId: seed.OrderId})

	require.NoError(t, err)
	assert.InDelta(t, 20.0, result.NetPnL, 1e-9, "(110 - 100) × 2")

	var candidateId, fillId string
	var entry, exit, qty, gross, net float64
	require.NoError(t, db.QueryRow(`
		SELECT candidate_id, paper_fill_id, entry_price, exit_price, quantity, gross_pnl, net_pnl
		FROM trade_outcomes`).Scan(&candidateId, &fillId, &entry, &exit, &qty, &gross, &net))
	assert.Equal(t, seed.CandidateId, candidateId)
	assert.Equal(t, seed.FillId, fillId)
	assert.Equal(t, 100.0, entry)
	assert.Equal(t, 110.0, exit)
	assert.Equal(t, 2.0, qty)
	assert.InDelta(t, 20.0, gross, 1e-9)
	assert.InDelta(t, 20.0, net, 1e-9, "fees are zero")

	var posQty float64
	require.NoError(t, db.QueryRow(`SELECT quantity FROM positions WHERE symbol = 'BTCUSDT'`).Scan(&posQty))
	assert.Equal(t, 0.0, posQty)
}

func TestHandle_BuyClosedAtLoss_NegativePnL(t *testing.T) {
	db := testutil.Postgres(t)
	seed := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)

	result, err := newHandler(db, 90).Handle(context.Background(), orderclose.Command{PaperOrderId: seed.OrderId})

	require.NoError(t, err)
	assert.InDelta(t, -20.0, result.NetPnL, 1e-9)
}

func TestHandle_UnknownOrder_ReturnsErrorAndWritesNothing(t *testing.T) {
	db := testutil.Postgres(t)

	_, err := newHandler(db, 110).Handle(context.Background(), orderclose.Command{PaperOrderId: "does-not-exist"})

	assert.Error(t, err)
	assert.Equal(t, 0, testutil.CountRows(t, db, "trade_outcomes"))
}
