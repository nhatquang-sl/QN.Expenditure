package kucoin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixedNow sits 30 minutes into the 10:00 hourly candle, so that candle is in progress.
var fixedNow = time.Date(2026, 9, 16, 10, 30, 0, 0, time.UTC)

// kuCoinRow builds a KuCoin candle row: [time, open, close, high, low, volume, turnover].
func kuCoinRow(openTime time.Time, price float64) []string {
	p := strconv.FormatFloat(price, 'f', 2, 64)
	return []string{strconv.FormatInt(openTime.Unix(), 10), p, p, p, p, "1.5", "100"}
}

// hourlyRowsNewestFirst returns n hourly rows ending with the candle that opens at lastOpen,
// newest first, as KuCoin does. Prices are 1, 2, ... n from oldest to newest.
func hourlyRowsNewestFirst(lastOpen time.Time, n int) [][]string {
	rows := make([][]string, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, kuCoinRow(lastOpen.Add(-time.Duration(i)*time.Hour), float64(n-i)))
	}
	return rows
}

type stubKuCoin struct {
	server *httptest.Server
	query  url.Values
}

func newStubKuCoin(t *testing.T, code string, rows [][]string) *stubKuCoin {
	t.Helper()
	stub := &stubKuCoin{}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/market/candles", r.URL.Path)
		stub.query = r.URL.Query()
		_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "data": rows})
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func newTestService(baseURL string) *Service {
	svc := NewService(Config{BaseUrl: baseURL})
	svc.now = func() time.Time { return fixedNow }
	return svc
}

func TestGetClosedCandles_DropsInProgressCandle(t *testing.T) {
	inProgressOpen := time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC)
	stub := newStubKuCoin(t, "200000", hourlyRowsNewestFirst(inProgressOpen, 4))

	candles, err := newTestService(stub.server.URL).GetClosedCandles(context.Background(), "BTCUSDT", "1hour", 10)

	require.NoError(t, err)
	require.Len(t, candles, 3, "the 10:00 candle closes at 11:00, after now, so it must be dropped")
	last := candles[len(candles)-1]
	assert.Equal(t, time.Date(2026, 9, 16, 9, 0, 0, 0, time.UTC), last.OpenTime)
	assert.Equal(t, time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC), last.CloseTime)
	for _, c := range candles {
		assert.True(t, c.IsClosed)
		assert.False(t, c.CloseTime.After(fixedNow))
	}
}

func TestGetClosedCandles_CandleClosingExactlyNow_IsClosed(t *testing.T) {
	// The 09:30 30min candle closes at exactly 10:30 == now.
	open := time.Date(2026, 9, 16, 9, 30, 0, 0, time.UTC)
	stub := newStubKuCoin(t, "200000", [][]string{kuCoinRow(open, 100)})

	candles, err := newTestService(stub.server.URL).GetClosedCandles(context.Background(), "BTCUSDT", "30min", 10)

	require.NoError(t, err)
	require.Len(t, candles, 1)
	assert.True(t, candles[0].IsClosed)
}

func TestGetClosedCandles_ReturnsOldestFirstWithCanonicalSymbol(t *testing.T) {
	lastClosedOpen := time.Date(2026, 9, 16, 9, 0, 0, 0, time.UTC)
	stub := newStubKuCoin(t, "200000", hourlyRowsNewestFirst(lastClosedOpen, 3))

	candles, err := newTestService(stub.server.URL).GetClosedCandles(context.Background(), "BTCUSDT", "1hour", 10)

	require.NoError(t, err)
	require.Len(t, candles, 3)
	assert.Equal(t, []float64{1, 2, 3}, []float64{candles[0].Close, candles[1].Close, candles[2].Close})
	for _, c := range candles {
		assert.Equal(t, "BTCUSDT", c.Symbol)
		assert.Equal(t, "1hour", c.Timeframe)
	}
}

func TestGetClosedCandles_RequestsExplicitWindowOfLimitPlusOne(t *testing.T) {
	stub := newStubKuCoin(t, "200000", nil)

	_, err := newTestService(stub.server.URL).GetClosedCandles(context.Background(), "BTCUSDT", "1hour", 1000)

	require.NoError(t, err)
	assert.Equal(t, "BTC-USDT", stub.query.Get("symbol"))
	assert.Equal(t, "1hour", stub.query.Get("type"))
	assert.Equal(t, strconv.FormatInt(fixedNow.Unix(), 10), stub.query.Get("endAt"))
	assert.Equal(t, strconv.FormatInt(fixedNow.Add(-1001*time.Hour).Unix(), 10), stub.query.Get("startAt"),
		"without startAt/endAt KuCoin returns only 100 rows")
}

func TestGetClosedCandles_TrimsToLimit(t *testing.T) {
	inProgressOpen := time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC)
	stub := newStubKuCoin(t, "200000", hourlyRowsNewestFirst(inProgressOpen, 6))

	candles, err := newTestService(stub.server.URL).GetClosedCandles(context.Background(), "BTCUSDT", "1hour", 2)

	require.NoError(t, err)
	require.Len(t, candles, 2)
	assert.Equal(t, time.Date(2026, 9, 16, 9, 0, 0, 0, time.UTC), candles[1].OpenTime, "keeps the most recent closed candles")
}

func TestGetClosedCandles_Errors(t *testing.T) {
	stub := newStubKuCoin(t, "200000", nil)
	svc := newTestService(stub.server.URL)

	tests := []struct {
		name      string
		timeframe string
		limit     int
	}{
		{"unsupported timeframe", "2min", 10},
		{"zero limit", "1hour", 0},
		{"limit at KuCoin cap", "1hour", maxCandlesPerRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.GetClosedCandles(context.Background(), "BTCUSDT", tc.timeframe, tc.limit)
			assert.Error(t, err)
		})
	}
}

func TestGetClosedCandles_NonSuccessCode_ReturnsError(t *testing.T) {
	stub := newStubKuCoin(t, "400100", nil)

	_, err := newTestService(stub.server.URL).GetClosedCandles(context.Background(), "BTCUSDT", "1hour", 10)

	assert.ErrorContains(t, err, "400100")
}
