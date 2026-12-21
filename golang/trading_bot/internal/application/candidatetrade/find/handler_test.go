package findcandidatetrade_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	findcandidatetrade "trading_bot/internal/application/candidatetrade/find"
	"trading_bot/internal/database/generated"
	"trading_bot/internal/indicator"
	"trading_bot/internal/marketdata"
	"trading_bot/internal/strategy"
	"trading_bot/internal/strategy/divergence"
	"trading_bot/tests/testutil"
)

const (
	fixtureSymbol    = "BTCUSDT"
	fixtureTimeframe = "1hour"
	candleLimit      = 1000
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// --- Test doubles ---

// fakeInserter records every InsertCandidateTrade call instead of hitting a database.
type fakeInserter struct {
	mu       sync.Mutex
	calls    []generated.InsertCandidateTradeParams
	affected int64
	err      error
}

func newFakeInserter() *fakeInserter { return &fakeInserter{affected: 1} }

func (f *fakeInserter) InsertCandidateTrade(_ context.Context, arg generated.InsertCandidateTradeParams) (sql.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, arg)
	if f.err != nil {
		return nil, f.err
	}
	return fakeResult(f.affected), nil
}

type fakeResult int64

func (r fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r fakeResult) RowsAffected() (int64, error) { return int64(r), nil }

// alwaysSignal is a Strategy that returns the same Signal on every call. Used to drive
// the trade-creation path, because the fixture candles do not contain a divergence.
type alwaysSignal struct{ sig strategy.Signal }

func (s alwaysSignal) Evaluate(strategy.MarketContext) (*strategy.Signal, error) {
	sig := s.sig
	sig.Reasons = append([]string(nil), s.sig.Reasons...)
	return &sig, nil
}

type failingCandleSource struct{ err error }

func (f failingCandleSource) GetClosedCandles(context.Context, string, string, int) ([]marketdata.Candle, error) {
	return nil, f.err
}

// --- Helpers ---

func fixturePath() string {
	_, file, _, _ := runtime.Caller(0)
	// .../trading_bot/internal/application/candidatetrade/find/handler_test.go: up 4 levels to trading_bot root
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "tests", "fixtures", "BTCUSDT_1h_200.json")
}

func fixtureCandles(t *testing.T) []marketdata.Candle {
	t.Helper()
	candles, err := testutil.NewFileCandleRepository(fixturePath()).
		GetClosedCandles(context.Background(), fixtureSymbol, fixtureTimeframe, candleLimit)
	require.NoError(t, err)
	require.NotEmpty(t, candles)
	return candles
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func fixtureCommand() findcandidatetrade.Command {
	return findcandidatetrade.Command{Symbol: fixtureSymbol, Timeframe: fixtureTimeframe, CandleLimit: candleLimit}
}

func newHandler(strat strategy.Strategy, ins *fakeInserter) interface {
	Handle(context.Context, findcandidatetrade.Command) (findcandidatetrade.Result, error)
} {
	return findcandidatetrade.NewHandler(
		testutil.NewFileCandleRepository(fixturePath()),
		indicator.NewEngine(indicator.DefaultConfig()),
		strat,
		ins,
		discardLogger(),
	)
}

var buySignal = strategy.Signal{
	Side:    strategy.SideBuy,
	Score:   65,
	Reasons: []string{strategy.ReasonRSIBullishDivergence, strategy.ReasonRSISlopeRising},
}

// --- Seam 3: DivergenceStrategy end to end ---

func TestHandle_DivergenceStrategy_FixtureWithoutDivergence_CreatesNoTrade(t *testing.T) {
	// Guard: this test relies on the fixture producing no divergence. If the fixture
	// changes and starts producing one, replace this with a trade-created assertion.
	snap, err := indicator.NewEngine(indicator.DefaultConfig()).Calculate(fixtureCandles(t))
	require.NoError(t, err)
	require.Equal(t, indicator.DivergenceNone, snap.DivergenceType, "fixture expectation changed")

	ins := newFakeInserter()
	h := newHandler(divergence.New(), ins)

	result, err := h.Handle(context.Background(), fixtureCommand())

	require.NoError(t, err)
	assert.Empty(t, result.TradeId)
	assert.Empty(t, ins.calls, "no insert expected when the strategy returns no signal")
}

func TestHandle_DivergenceStrategy_Deterministic(t *testing.T) {
	ins := newFakeInserter()
	h := newHandler(divergence.New(), ins)

	first, err := h.Handle(context.Background(), fixtureCommand())
	require.NoError(t, err)
	second, err := h.Handle(context.Background(), fixtureCommand())
	require.NoError(t, err)

	assert.Equal(t, first, second)
	assert.Empty(t, ins.calls)
}

// --- Trade-creation path (signal forced via stub strategy) ---

func TestHandle_Signal_PersistsFullCandidateTradeSnapshot(t *testing.T) {
	candles := fixtureCandles(t)
	last := candles[len(candles)-1]
	snap, err := indicator.NewEngine(indicator.DefaultConfig()).Calculate(candles)
	require.NoError(t, err)

	ins := newFakeInserter()
	h := newHandler(alwaysSignal{sig: buySignal}, ins)

	result, err := h.Handle(context.Background(), fixtureCommand())

	require.NoError(t, err)
	require.Len(t, ins.calls, 1)
	p := ins.calls[0]

	assert.Equal(t, p.Id, result.TradeId)
	assert.Regexp(t, uuidV4, p.Id)

	assert.Equal(t, fixtureSymbol, p.Symbol)
	assert.Equal(t, fixtureTimeframe, p.Timeframe)
	assert.Equal(t, string(strategy.SideBuy), p.Side)
	assert.Equal(t, last.Close, p.EntryPrice, "EntryPrice must be the triggering candle's close")
	assert.Equal(t, divergence.StrategyName, p.StrategyName)
	assert.Equal(t, divergence.StrategyVersion, p.StrategyVersion)
	assert.Equal(t, int32(65), p.Score)
	assert.Equal(t, buySignal.Reasons, p.Reasons)

	assert.Equal(t, snap.RSI, p.Rsi)
	assert.Equal(t, snap.BBUpper, p.BbUpper)
	assert.Equal(t, snap.BBMiddle, p.BbMiddle)
	assert.Equal(t, snap.BBLower, p.BbLower)
	assert.Equal(t, snap.BBWidth, p.BbWidth)
	assert.Equal(t, snap.BBPercentB, p.BbPercentB)
	assert.Equal(t, snap.RSISlope, p.RsiSlope)
	assert.Equal(t, int32(snap.DivergenceType), p.DivergenceType)

	wantKey := "BTCUSDT:1hour:" + last.CloseTime.UTC().Format(time.RFC3339) + ":RSI_DIVERGENCE:1.0.0"
	assert.Equal(t, wantKey, p.IdempotencyKey)
	assert.False(t, p.CreatedAt.IsZero())
}

func TestHandle_SameCandleTwice_SecondCallIsDeduplicatedInMemory(t *testing.T) {
	ins := newFakeInserter()
	h := newHandler(alwaysSignal{sig: buySignal}, ins)

	first, err := h.Handle(context.Background(), fixtureCommand())
	require.NoError(t, err)
	second, err := h.Handle(context.Background(), fixtureCommand())
	require.NoError(t, err)

	assert.NotEmpty(t, first.TradeId)
	assert.Equal(t, findcandidatetrade.Result{}, second)
	assert.Len(t, ins.calls, 1, "duplicate must not reach the database")
}

func TestHandle_Signal_DeterministicAcrossFreshHandlers(t *testing.T) {
	run := func() generated.InsertCandidateTradeParams {
		ins := newFakeInserter()
		_, err := newHandler(alwaysSignal{sig: buySignal}, ins).Handle(context.Background(), fixtureCommand())
		require.NoError(t, err)
		require.Len(t, ins.calls, 1)
		p := ins.calls[0]
		p.Id, p.CreatedAt = "", time.Time{} // excluded: legitimately differ per run
		return p
	}

	assert.Equal(t, run(), run())
}

// --- Idempotency across restarts and failures ---

func newHandlerWithLogger(ins *fakeInserter, logger *slog.Logger) interface {
	Handle(context.Context, findcandidatetrade.Command) (findcandidatetrade.Result, error)
} {
	return findcandidatetrade.NewHandler(
		testutil.NewFileCandleRepository(fixturePath()),
		indicator.NewEngine(indicator.DefaultConfig()),
		alwaysSignal{sig: buySignal},
		ins,
		logger,
	)
}

func TestHandle_AlreadyInDatabase_ReturnsEmptyResultAndDoesNotLog(t *testing.T) {
	// Simulates a restart: in-memory map is empty but the row already exists, so
	// ON CONFLICT DO NOTHING affects 0 rows. No TradeId must leak downstream, because
	// the freshly generated Id was never persisted.
	ins := newFakeInserter()
	ins.affected = 0
	var logs bytes.Buffer
	h := newHandlerWithLogger(ins, slog.New(slog.NewTextHandler(&logs, nil)))

	result, err := h.Handle(context.Background(), fixtureCommand())

	require.NoError(t, err)
	assert.Equal(t, findcandidatetrade.Result{}, result)
	assert.NotContains(t, logs.String(), "candidate_trade_created")
}

func TestHandle_AlreadyInDatabase_IsRememberedInMemory(t *testing.T) {
	ins := newFakeInserter()
	ins.affected = 0
	h := newHandler(alwaysSignal{sig: buySignal}, ins)

	_, err := h.Handle(context.Background(), fixtureCommand())
	require.NoError(t, err)
	_, err = h.Handle(context.Background(), fixtureCommand())
	require.NoError(t, err)

	assert.Len(t, ins.calls, 1, "a key confirmed as persisted must not hit the database again")
}

func TestHandle_NewInsert_LogsCreatedEvent(t *testing.T) {
	ins := newFakeInserter()
	var logs bytes.Buffer
	h := newHandlerWithLogger(ins, slog.New(slog.NewTextHandler(&logs, nil)))

	result, err := h.Handle(context.Background(), fixtureCommand())

	require.NoError(t, err)
	assert.Contains(t, logs.String(), "candidate_trade_created")
	assert.Contains(t, logs.String(), "id="+result.TradeId)
}

func TestHandle_InsertFails_KeyIsReleasedSoNextPollRetries(t *testing.T) {
	ins := newFakeInserter()
	ins.err = errors.New("db down")
	h := newHandler(alwaysSignal{sig: buySignal}, ins)

	_, err := h.Handle(context.Background(), fixtureCommand())
	require.Error(t, err)

	ins.err = nil // database recovers before the next poll
	result, err := h.Handle(context.Background(), fixtureCommand())

	require.NoError(t, err)
	assert.NotEmpty(t, result.TradeId, "a failed insert must not poison the in-memory dedup map")
	assert.Len(t, ins.calls, 2)
}

func TestHandle_ConcurrentCallsForSameCandle_InsertOnce(t *testing.T) {
	ins := newFakeInserter()
	h := newHandler(alwaysSignal{sig: buySignal}, ins)

	const callers = 8
	results := make([]findcandidatetrade.Result, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := h.Handle(context.Background(), fixtureCommand())
			assert.NoError(t, err)
			results[i] = r
		}()
	}
	wg.Wait()

	created := 0
	for _, r := range results {
		if r.TradeId != "" {
			created++
		}
	}
	assert.Equal(t, 1, created)
	assert.Len(t, ins.calls, 1)
}

// --- Error propagation ---

func TestHandle_CandleSourceError_IsReturned(t *testing.T) {
	wantErr := errors.New("kucoin down")
	ins := newFakeInserter()
	h := findcandidatetrade.NewHandler(
		failingCandleSource{err: wantErr},
		indicator.NewEngine(indicator.DefaultConfig()),
		alwaysSignal{sig: buySignal},
		ins,
		discardLogger(),
	)

	_, err := h.Handle(context.Background(), fixtureCommand())

	assert.ErrorIs(t, err, wantErr)
	assert.Empty(t, ins.calls)
}

func TestHandle_InsertError_IsReturned(t *testing.T) {
	wantErr := errors.New("db down")
	ins := newFakeInserter()
	ins.err = wantErr

	_, err := newHandler(alwaysSignal{sig: buySignal}, ins).Handle(context.Background(), fixtureCommand())

	assert.ErrorIs(t, err, wantErr)
}
