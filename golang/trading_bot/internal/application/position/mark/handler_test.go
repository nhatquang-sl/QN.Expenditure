package positionmark_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	positionmark "trading_bot/internal/application/position/mark"
	"trading_bot/internal/database/generated"
	"trading_bot/internal/marketdata"
	"trading_bot/tests/testutil"
)

// pricesBySymbol returns a fixed latest close per symbol, or an error for symbols not listed.
type pricesBySymbol map[string]float64

func (p pricesBySymbol) GetClosedCandles(_ context.Context, symbol, timeframe string, _ int) ([]marketdata.Candle, error) {
	price, ok := p[symbol]
	if !ok {
		return nil, assert.AnError
	}
	open := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	return []marketdata.Candle{{Symbol: symbol, Timeframe: timeframe, OpenTime: open, CloseTime: open.Add(15 * time.Minute),
		Open: price, High: price, Low: price, Close: price, IsClosed: true}}, nil
}

func runMark(t *testing.T, db *sql.DB, prices pricesBySymbol) positionmark.Result {
	t.Helper()
	h := positionmark.NewHandler(generated.New(db), prices, slog.New(slog.NewTextHandler(io.Discard, nil)))
	result, err := h.Handle(context.Background(), positionmark.Command{})
	require.NoError(t, err)
	return result
}

func mark(t *testing.T, db *sql.DB, orderId string) (price, unrealised float64) {
	t.Helper()
	require.NoError(t, db.QueryRow(`SELECT current_price, unrealized_pnl FROM positions WHERE paper_order_id = $1`, orderId).
		Scan(&price, &unrealised))
	return price, unrealised
}

func TestHandle_MarksEveryOpenLotToLatestClose(t *testing.T) {
	db := testutil.Postgres(t)
	a := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	b := testutil.SeedFilledBuy(t, db, "BTCUSDT", 1, 90)

	result := runMark(t, db, pricesBySymbol{"BTCUSDT": 110})

	assert.Equal(t, 1, result.SymbolsMarked)
	price, upnl := mark(t, db, a.OrderId)
	assert.Equal(t, 110.0, price)
	assert.InDelta(t, 20.0, upnl, 1e-9, "(110 - 100) × 2")
	price, upnl = mark(t, db, b.OrderId)
	assert.Equal(t, 110.0, price)
	assert.InDelta(t, 20.0, upnl, 1e-9, "(110 - 90) × 1")
}

func TestHandle_ClosedLotIsNotMarked(t *testing.T) {
	db := testutil.Postgres(t)
	closed := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	testutil.SeedOutcome(t, db, closed, 0, time.Now().UTC())

	result := runMark(t, db, pricesBySymbol{"BTCUSDT": 110})

	assert.Equal(t, 0, result.SymbolsMarked)
	price, _ := mark(t, db, closed.OrderId)
	assert.Equal(t, 100.0, price)
}

func TestHandle_PriceErrorOnOneSymbol_OthersStillMarked(t *testing.T) {
	db := testutil.Postgres(t)
	btc := testutil.SeedFilledBuy(t, db, "BTCUSDT", 1, 100)
	eth := testutil.SeedFilledBuy(t, db, "ETHUSDT", 1, 50)

	result := runMark(t, db, pricesBySymbol{"ETHUSDT": 60}) // BTCUSDT errors

	assert.Equal(t, 1, result.SymbolsMarked)
	btcPrice, _ := mark(t, db, btc.OrderId)
	ethPrice, _ := mark(t, db, eth.OrderId)
	assert.Equal(t, 100.0, btcPrice, "unchanged")
	assert.Equal(t, 60.0, ethPrice)
}
