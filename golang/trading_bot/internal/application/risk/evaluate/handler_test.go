package riskevaluate_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	riskevaluate "trading_bot/internal/application/risk/evaluate"
	"trading_bot/tests/testutil"
)

const startingCash = 10_000

func newHandler(t *testing.T) (riskevaluateHandler, *testDB) {
	t.Helper()
	return newHandlerWithCash(t, startingCash)
}

func newHandlerWithCash(t *testing.T, cash float64) (riskevaluateHandler, *testDB) {
	t.Helper()
	db := testutil.Postgres(t)
	testutil.SeedAccount(t, db, testutil.AccountSeed{StartingCash: cash})
	h := riskevaluate.NewHandler(db, riskevaluate.NewHardRiskGate(), 15*time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return h, &testDB{t: t, db: db}
}

func TestHandle_Approve_JournalsSnapshotContextAndDecision(t *testing.T) {
	h, tdb := newHandler(t)
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "BUY"})

	result, err := h.Handle(context.Background(), evaluateCmd(candidateId))

	require.NoError(t, err)
	assert.Equal(t, riskevaluate.DecisionApprove, result.Decision)
	assert.NotEmpty(t, result.DecisionId)

	decision, reasons, size := tdb.decisionFor(candidateId)
	assert.Equal(t, riskevaluate.DecisionApprove, decision)
	assert.Empty(t, reasons)
	assert.Equal(t, riskevaluate.DefaultLimits().OrderSizeUsdt, size, "position size is the configured order size")
	assert.Equal(t, 1, tdb.countFor("portfolio_snapshots", candidateId))
	assert.Equal(t, 1, tdb.countFor("risk_contexts", candidateId))
	assert.Equal(t, 0, testutil.CountRows(t, tdb.db, "paper_orders"), "risk/evaluate never creates orders")
}

func TestHandle_Reject_DecisionIsStillJournalled(t *testing.T) {
	h, tdb := newHandlerWithCash(t, 100) // below the 500 USDT order size
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "BUY"})

	result, err := h.Handle(context.Background(), evaluateCmd(candidateId))

	require.NoError(t, err)
	assert.Equal(t, riskevaluate.DecisionReject, result.Decision)

	decision, reasons, _ := tdb.decisionFor(candidateId)
	assert.Equal(t, riskevaluate.DecisionReject, decision)
	assert.Contains(t, reasons, riskevaluate.ReasonInsufficientBalance)
	assert.Equal(t, 0, testutil.CountRows(t, tdb.db, "paper_orders"))
}

func TestHandle_UnknownCandidate_ReturnsError(t *testing.T) {
	h, tdb := newHandler(t)

	_, err := h.Handle(context.Background(), evaluateCmd("does-not-exist"))

	assert.Error(t, err)
	assert.Equal(t, 0, testutil.CountRows(t, tdb.db, "risk_decisions"))
}

// Bug 1: OPEN orders were invisible to the gate, so they accumulated without limit.
func TestHandle_OpenBuyOrdersCountTowardsMaxOpenPositions(t *testing.T) {
	h, tdb := newHandler(t)
	for _, symbol := range []string{"BTCUSDT", "ETHUSDT", "SOLUSDT", "XRPUSDT", "ADAUSDT"} {
		testutil.SeedOpenBuy(t, tdb.db, symbol, 1, 100)
	}
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Symbol: "DOTUSDT", Side: "BUY"})

	result, err := h.Handle(context.Background(), evaluateCmd(candidateId))

	require.NoError(t, err)
	assert.Equal(t, riskevaluate.DecisionReject, result.Decision)
	_, reasons, _ := tdb.decisionFor(candidateId)
	assert.Contains(t, reasons, riskevaluate.ReasonMaxOpenPositionsReached)
}

func TestHandle_OpenBuyNotionalCountsTowardsSymbolExposure(t *testing.T) {
	h, tdb := newHandler(t)
	for range 4 {
		testutil.SeedOpenBuy(t, tdb.db, "BTCUSDT", 5, 100) // 4 × 500 = 2000 = MaxSymbolExposureUsdt
	}
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "BUY"})

	_, err := h.Handle(context.Background(), evaluateCmd(candidateId))

	require.NoError(t, err)
	_, reasons, _ := tdb.decisionFor(candidateId)
	assert.Contains(t, reasons, riskevaluate.ReasonSymbolExposureExceeded)
}

func TestHandle_SnapshotUsesPaperCashLedger(t *testing.T) {
	h, tdb := newHandler(t)
	closed := testutil.SeedFilledBuy(t, tdb.db, "ETHUSDT", 1, 100)
	testutil.SeedOutcome(t, tdb.db, closed, 20, time.Now().UTC()) // realised +20
	testutil.SeedFilledBuy(t, tdb.db, "BTCUSDT", 10, 100)         // open lot, cost 1000
	testutil.SeedOpenBuy(t, tdb.db, "SOLUSDT", 5, 100)            // OPEN BUY, notional 500
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Symbol: "XRPUSDT", Side: "BUY"})

	_, err := h.Handle(context.Background(), evaluateCmd(candidateId))
	require.NoError(t, err)

	var equity, cash, exposure float64
	var openPositions int
	require.NoError(t, tdb.db.QueryRow(`
		SELECT equity, available_cash, total_exposure, open_positions
		FROM portfolio_snapshots WHERE candidate_id = $1`, candidateId).
		Scan(&equity, &cash, &exposure, &openPositions))
	assert.InDelta(t, 8520.0, cash, 1e-9, "10000 + 20 realised - 1000 lot cost - 500 OPEN notional")
	assert.InDelta(t, 1500.0, exposure, 1e-9, "lot at market + OPEN notional")
	assert.InDelta(t, 10020.0, equity, 1e-9, "starting cash + realised + unrealised")
	assert.Equal(t, 2, openPositions, "one lot + one OPEN BUY")
}

// Bug 4: a second evaluation wrote nothing (ON CONFLICT DO NOTHING) but
// returned fresh Ids for rows that were never stored.
func TestHandle_EvaluateTwice_ReturnsTheSameDecision(t *testing.T) {
	h, tdb := newHandler(t)
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "BUY"})

	first, err := h.Handle(context.Background(), evaluateCmd(candidateId))
	require.NoError(t, err)
	second, err := h.Handle(context.Background(), evaluateCmd(candidateId))
	require.NoError(t, err)

	assert.Equal(t, first, second)
	var storedId string
	require.NoError(t, tdb.db.QueryRow(`SELECT id FROM risk_decisions WHERE candidate_id = $1`, candidateId).Scan(&storedId))
	assert.Equal(t, storedId, second.DecisionId, "the returned Id is the stored row")
	for _, table := range []string{"portfolio_snapshots", "risk_contexts", "risk_decisions"} {
		assert.Equal(t, 1, tdb.countFor(table, candidateId), table)
	}
}

// Bug 4: the symbol×timeframe goroutines evaluate concurrently. Without
// serialisation they all read the same open-position count and all pass the limit.
func TestHandle_ConcurrentEvaluationsAtPositionLimit_ApproveOnlyTheFreeSlot(t *testing.T) {
	h, tdb := newHandler(t)
	for _, symbol := range []string{"BTCUSDT", "ETHUSDT", "SOLUSDT", "XRPUSDT"} {
		testutil.SeedOpenBuy(t, tdb.db, symbol, 1, 100) // 4 of MaxOpenPositions 5
	}
	const callers = 6
	candidates := make([]string, callers)
	for i := range callers {
		candidates[i] = testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Symbol: fmt.Sprintf("NEW%dUSDT", i), Side: "BUY"})
	}
	// order/create only runs after every evaluation in the tick, so each
	// approval must be visible to the next evaluation through its decision alone.
	results := make([]riskevaluate.Result, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = h.Handle(context.Background(), evaluateCmd(candidates[i]))
		}()
	}
	wg.Wait()

	approved := 0
	for i := range callers {
		require.NoError(t, errs[i])
		if results[i].Decision == riskevaluate.DecisionApprove {
			approved++
		}
	}
	assert.Equal(t, 1, approved, "only one slot was free")
}

func TestHandle_SellWithoutOpenLots_RejectsNoPositionToSell(t *testing.T) {
	h, tdb := newHandler(t)
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "SELL"})

	result, err := h.Handle(context.Background(), evaluateCmd(candidateId))

	require.NoError(t, err)
	assert.Equal(t, riskevaluate.DecisionReject, result.Decision)
	_, reasons, _ := tdb.decisionFor(candidateId)
	assert.Equal(t, []string{riskevaluate.ReasonNoPositionToSell}, reasons)
}

func TestHandle_SecondSellBeforeFirstOrders_RejectsSellAlreadyPending(t *testing.T) {
	h, tdb := newHandler(t)
	testutil.SeedFilledBuy(t, tdb.db, "BTCUSDT", 2, 100)
	first := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "SELL", EntryPrice: 110})
	second := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "SELL", EntryPrice: 111})

	firstResult, err := h.Handle(context.Background(), evaluateCmd(first))
	require.NoError(t, err)
	secondResult, err := h.Handle(context.Background(), evaluateCmd(second))
	require.NoError(t, err)

	assert.Equal(t, riskevaluate.DecisionApprove, firstResult.Decision)
	_, _, size := tdb.decisionFor(first)
	assert.InDelta(t, 220.0, size, 1e-9, "2 open × 110")
	assert.Equal(t, riskevaluate.DecisionReject, secondResult.Decision)
	_, reasons, _ := tdb.decisionFor(second)
	assert.Contains(t, reasons, riskevaluate.ReasonSellAlreadyPending)
}

// --- helpers ---

// evaluateCmd evaluates a candidate for the default user.
func evaluateCmd(candidateId string) riskevaluate.Command {
	return riskevaluate.Command{TradeId: candidateId, UserId: testutil.DefaultUserId}
}

type riskevaluateHandler interface {
	Handle(context.Context, riskevaluate.Command) (riskevaluate.Result, error)
}

type testDB struct {
	t  *testing.T
	db *sql.DB
}

func (d *testDB) decisionFor(candidateId string) (string, []string, float64) {
	d.t.Helper()
	var decision string
	var reasons pq.StringArray
	var size float64
	err := d.db.QueryRow(`SELECT decision, reasons, position_size FROM risk_decisions WHERE candidate_id = $1`, candidateId).
		Scan(&decision, &reasons, &size)
	require.NoError(d.t, err)
	return decision, reasons, size
}

// countFor counts rows in a candidate-keyed journal table. table must be a trusted identifier.
func (d *testDB) countFor(table, candidateId string) int {
	d.t.Helper()
	var n int
	require.NoError(d.t, d.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE candidate_id = $1`, candidateId).Scan(&n))
	return n
}
