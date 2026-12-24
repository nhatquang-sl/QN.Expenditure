// Package integration_test runs the Week 3–4 paper trading lifecycle end to end
// against real Postgres: every handler is real, only KuCoin is faked.
package integration_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	closerequestprocess "trading_bot/internal/application/closerequest/process"
	orderclose "trading_bot/internal/application/order/close"
	ordercreate "trading_bot/internal/application/order/create"
	orderfill "trading_bot/internal/application/order/fill"
	positionmark "trading_bot/internal/application/position/mark"
	riskevaluate "trading_bot/internal/application/risk/evaluate"
	risksweep "trading_bot/internal/application/risk/sweep"
	"trading_bot/internal/database/generated"
	"trading_bot/internal/marketdata"
	"trading_bot/tests/testutil"

	app "qn.expenditure/shared/app"
)

// market is a fake KuCoin: every symbol trades in the same range. Its single
// candle opens just after "now", so it postdates every order created so far.
type market struct {
	mu               sync.Mutex
	low, high, close float64
}

func (m *market) set(low, high, close float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.low, m.high, m.close = low, high, close
}

func (m *market) GetClosedCandles(_ context.Context, symbol, timeframe string, _ int) ([]marketdata.Candle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	open := time.Now().UTC().Add(time.Minute)
	return []marketdata.Candle{{
		Symbol: symbol, Timeframe: timeframe, OpenTime: open, CloseTime: open.Add(15 * time.Minute),
		Open: m.close, High: m.high, Low: m.low, Close: m.close, IsClosed: true,
	}}, nil
}

type pipeline struct {
	t        *testing.T
	db       *sql.DB
	market   *market
	evaluate app.Handler[riskevaluate.Command, riskevaluate.Result]
	sweep    app.Handler[risksweep.Command, risksweep.Result]
	create   app.Handler[ordercreate.Command, ordercreate.Result]
	fill     app.Handler[orderfill.Command, orderfill.Result]
	mark     app.Handler[positionmark.Command, positionmark.Result]
	close    app.Handler[orderclose.Command, orderclose.Result]
	requests app.Handler[closerequestprocess.Command, closerequestprocess.Result]
}

func newPipeline(t *testing.T) *pipeline {
	t.Helper()
	db := testutil.Postgres(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := &market{}
	queries := generated.New(db)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: testutil.DefaultUserId, StartingCash: 10_000})
	const candidateMaxAge = 15 * time.Minute
	evaluate := riskevaluate.NewHandler(db, riskevaluate.NewHardRiskGate(), candidateMaxAge, logger)
	closeOrder := orderclose.NewHandler(db, m, logger)
	return &pipeline{
		t: t, db: db, market: m,
		evaluate: evaluate,
		sweep:    risksweep.NewHandler(queries, evaluate, candidateMaxAge, logger),
		create:   ordercreate.NewHandler(db, candidateMaxAge, logger),
		fill:     orderfill.NewHandler(db, m, logger),
		mark:     positionmark.NewHandler(queries, m, logger),
		close:    closeOrder,
		requests: closerequestprocess.NewHandler(queries, closeOrder, logger),
	}
}

// signal persists a candidate and evaluates it for the default user, as the
// tick's risk/sweep does after candidatetrade/find.
func (p *pipeline) signal(symbol, side string, entry float64) (string, riskevaluate.Result) {
	p.t.Helper()
	candidateId := testutil.SeedCandidate(p.t, p.db, testutil.CandidateSeed{Symbol: symbol, Side: side, EntryPrice: entry})
	return candidateId, p.evaluateFor(candidateId, testutil.DefaultUserId)
}

// evaluateFor risk-evaluates a persisted candidate for one user.
func (p *pipeline) evaluateFor(candidateId, userId string) riskevaluate.Result {
	p.t.Helper()
	result, err := p.evaluate.Handle(context.Background(), riskevaluate.Command{TradeId: candidateId, UserId: userId})
	require.NoError(p.t, err)
	return result
}

// tick runs the once-per-tick handlers in pipeline.run's order (cmd/main.go),
// from risk/sweep on.
func (p *pipeline) tick() {
	p.t.Helper()
	ctx := context.Background()
	_, err := p.sweep.Handle(ctx, risksweep.Command{})
	require.NoError(p.t, err)
	_, err = p.create.Handle(ctx, ordercreate.Command{})
	require.NoError(p.t, err)
	_, err = p.fill.Handle(ctx, orderfill.Command{})
	require.NoError(p.t, err)
	_, err = p.requests.Handle(ctx, closerequestprocess.Command{})
	require.NoError(p.t, err)
	_, err = p.mark.Handle(ctx, positionmark.Command{})
	require.NoError(p.t, err)
}

// orderFor returns the default user's order for a candidate.
func (p *pipeline) orderFor(candidateId string) (id, status string, quantity float64) {
	p.t.Helper()
	return p.orderForUser(candidateId, testutil.DefaultUserId)
}

func (p *pipeline) orderForUser(candidateId, userId string) (id, status string, quantity float64) {
	p.t.Helper()
	require.NoError(p.t, p.db.QueryRow(
		`SELECT id, status, quantity FROM paper_orders WHERE candidate_id = $1 AND user_id = $2`, candidateId, userId).
		Scan(&id, &status, &quantity))
	return id, status, quantity
}

func (p *pipeline) closeRequest(id string) (status string, netPnl sql.NullFloat64, reason sql.NullString) {
	p.t.Helper()
	require.NoError(p.t, p.db.QueryRow(`SELECT status, net_pnl, error FROM close_requests WHERE id = $1`, id).
		Scan(&status, &netPnl, &reason))
	return status, netPnl, reason
}

// countForUserAndCandidate counts a user's rows for one candidate. table must be a trusted identifier.
func (p *pipeline) countForUserAndCandidate(table, userId, candidateId string) int {
	p.t.Helper()
	var n int
	require.NoError(p.t, p.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE user_id = $1 AND candidate_id = $2`,
		userId, candidateId).Scan(&n))
	return n
}

// countForUser counts a user's rows in a journal table. table must be a trusted identifier.
func (p *pipeline) countForUser(table, userId string) int {
	p.t.Helper()
	var n int
	require.NoError(p.t, p.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE user_id = $1`, userId).Scan(&n))
	return n
}

var journalTables = []string{
	"candidate_trades", "portfolio_snapshots", "risk_contexts", "risk_decisions",
	"paper_orders", "paper_fills", "positions", "trade_outcomes", "close_requests",
}

func (p *pipeline) rowCounts() map[string]int {
	p.t.Helper()
	counts := make(map[string]int, len(journalTables))
	for _, table := range journalTables {
		counts[table] = testutil.CountRows(p.t, p.db, table)
	}
	return counts
}

func TestPipeline_BuyFillMarkAndManualClose(t *testing.T) {
	p := newPipeline(t)
	ctx := context.Background()

	candidateId, decision := p.signal("BTCUSDT", "BUY", 100)
	require.Equal(t, riskevaluate.DecisionApprove, decision.Decision)

	p.market.set(95, 105, 102) // crosses 100
	p.tick()

	orderId, status, quantity := p.orderFor(candidateId)
	assert.Equal(t, "FILLED", status)
	assert.InDelta(t, 5.0, quantity, 1e-9, "500 USDT order size / 100")

	var currentPrice, unrealised float64
	require.NoError(t, p.db.QueryRow(`SELECT current_price, unrealized_pnl FROM positions WHERE paper_order_id = $1`, orderId).
		Scan(&currentPrice, &unrealised))
	assert.Equal(t, 102.0, currentPrice, "marked to the latest close")
	assert.InDelta(t, 10.0, unrealised, 1e-9, "(102 - 100) × 5")

	p.market.set(109, 111, 110)
	result, err := p.close.Handle(ctx, orderclose.Command{PaperOrderId: orderId, UserId: testutil.DefaultUserId})
	require.NoError(t, err)
	assert.InDelta(t, 50.0, result.NetPnL, 1e-9, "(110 - 100) × 5")

	_, status, _ = p.orderFor(candidateId)
	assert.Equal(t, "CLOSED", status)

	// Re-running every handler adds nothing.
	before := p.rowCounts()
	p.tick()
	again, err := p.evaluate.Handle(ctx, riskevaluate.Command{TradeId: candidateId, UserId: testutil.DefaultUserId})
	require.NoError(t, err)
	assert.Equal(t, decision, again)
	_, err = p.close.Handle(ctx, orderclose.Command{PaperOrderId: orderId, UserId: testutil.DefaultUserId})
	assert.True(t, errors.Is(err, orderclose.ErrOrderNotClosable), "got %v", err)
	assert.Equal(t, before, p.rowCounts())
}

func TestPipeline_SellClosesEveryLongOnSymbol(t *testing.T) {
	p := newPipeline(t)
	ctx := context.Background()

	// Two BUYs on BTCUSDT and one on ETHUSDT, all filled at 100.
	buyA, _ := p.signal("BTCUSDT", "BUY", 100)
	buyB, _ := p.signal("BTCUSDT", "BUY", 100)
	buyEth, _ := p.signal("ETHUSDT", "BUY", 100)
	p.market.set(95, 105, 100)
	p.tick()

	// SELL at 120 approves, then orders all 10 BTCUSDT and fills.
	sellId, decision := p.signal("BTCUSDT", "SELL", 120)
	require.Equal(t, riskevaluate.DecisionApprove, decision.Decision)
	p.market.set(115, 125, 120) // High 125 ≥ 120
	p.tick()

	sellOrderId, status, quantity := p.orderFor(sellId)
	assert.Equal(t, "FILLED", status)
	assert.InDelta(t, 10.0, quantity, 1e-9, "both 5-unit lots")

	for _, buy := range []string{buyA, buyB} {
		_, status, _ := p.orderFor(buy)
		assert.Equal(t, "CLOSED", status)
	}
	_, ethStatus, _ := p.orderFor(buyEth)
	assert.Equal(t, "FILLED", ethStatus, "the ETHUSDT lot stays open")

	var outcomes int
	var total float64
	require.NoError(t, p.db.QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(net_pnl), 0) FROM trade_outcomes
		WHERE close_reason = 'SELL_SIGNAL' AND exit_paper_order_id = $1`, sellOrderId).Scan(&outcomes, &total))
	assert.Equal(t, 2, outcomes, "one outcome per lot")
	assert.InDelta(t, 200.0, total, 1e-9, "2 × (120 - 100) × 5")

	// A further SELL has nothing left to sell.
	_, again := p.signal("BTCUSDT", "SELL", 121)
	assert.Equal(t, riskevaluate.DecisionReject, again.Decision)

	// Re-running every handler adds nothing.
	before := p.rowCounts()
	p.tick()
	_, err := p.evaluate.Handle(ctx, riskevaluate.Command{TradeId: sellId, UserId: testutil.DefaultUserId})
	require.NoError(t, err)
	assert.Equal(t, before, p.rowCounts())
}

const userB = "user-b"

// A signal is shared market data; each subscribed user gets their own decision,
// judged against their own account.
func TestPipeline_SameSignalIsEvaluatedAgainstEachUsersOwnAccount(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedAccount(t, p.db, testutil.AccountSeed{UserId: userB, StartingCash: 100}) // below the 500 USDT order size
	candidateId := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "BUY", EntryPrice: 100})

	a := p.evaluateFor(candidateId, testutil.DefaultUserId)
	b := p.evaluateFor(candidateId, userB)

	assert.Equal(t, riskevaluate.DecisionApprove, a.Decision)
	assert.Equal(t, riskevaluate.DecisionReject, b.Decision, "user B cannot afford the order")
	assert.NotEqual(t, a.DecisionId, b.DecisionId)

	p.market.set(95, 105, 102)
	p.tick()

	_, status, _ := p.orderForUser(candidateId, testutil.DefaultUserId)
	assert.Equal(t, "FILLED", status)
	assert.Equal(t, 1, p.countForUser("positions", testutil.DefaultUserId))
	assert.Equal(t, 0, p.countForUser("paper_orders", userB), "a rejected user gets no order")
}

// Spot SELL closes the seller's longs on the symbol, never another user's.
func TestPipeline_SellClosesOnlyTheSellersOwnLots(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedAccount(t, p.db, testutil.AccountSeed{UserId: userB})

	// Both users buy the same BTCUSDT signal and fill at 100: one 5-unit lot each.
	buy := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "BUY", EntryPrice: 100})
	require.Equal(t, riskevaluate.DecisionApprove, p.evaluateFor(buy, testutil.DefaultUserId).Decision)
	require.Equal(t, riskevaluate.DecisionApprove, p.evaluateFor(buy, userB).Decision)
	p.market.set(95, 105, 100)
	p.tick()

	// Only user A acts on the SELL signal.
	sell := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "SELL", EntryPrice: 120})
	require.Equal(t, riskevaluate.DecisionApprove, p.evaluateFor(sell, testutil.DefaultUserId).Decision)
	p.market.set(115, 125, 120)
	p.tick()

	_, sellStatus, sellQuantity := p.orderForUser(sell, testutil.DefaultUserId)
	assert.Equal(t, "FILLED", sellStatus)
	assert.InDelta(t, 5.0, sellQuantity, 1e-9, "only user A's lot is sold")

	_, aStatus, _ := p.orderForUser(buy, testutil.DefaultUserId)
	_, bStatus, _ := p.orderForUser(buy, userB)
	assert.Equal(t, "CLOSED", aStatus)
	assert.Equal(t, "FILLED", bStatus, "user B's lot stays open")
	assert.Equal(t, 1, p.countForUser("trade_outcomes", testutil.DefaultUserId))
	assert.Equal(t, 0, p.countForUser("trade_outcomes", userB))
}

// Position slots are per user: a full portfolio for A leaves B's slots free.
func TestPipeline_OneUsersOpenPositionsDoNotUseAnothersSlots(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedAccount(t, p.db, testutil.AccountSeed{UserId: userB})
	// User A is at MaxOpenPositions (5): three open lots and two OPEN BUYs.
	for _, symbol := range []string{"BTCUSDT", "ETHUSDT", "SOLUSDT"} {
		testutil.SeedFilledBuy(t, p.db, symbol, 1, 100)
	}
	for _, symbol := range []string{"XRPUSDT", "ADAUSDT"} {
		testutil.SeedOpenBuy(t, p.db, symbol, 1, 100)
	}
	candidateId := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "DOTUSDT", Side: "BUY", EntryPrice: 100})

	a := p.evaluateFor(candidateId, testutil.DefaultUserId)
	b := p.evaluateFor(candidateId, userB)

	assert.Equal(t, riskevaluate.DecisionReject, a.Decision, "user A has no free slot")
	assert.Equal(t, riskevaluate.DecisionApprove, b.Decision, "user A's positions are not user B's")

	var bOpenPositions int
	require.NoError(t, p.db.QueryRow(
		`SELECT open_positions FROM portfolio_snapshots WHERE candidate_id = $1 AND user_id = $2`, candidateId, userB).
		Scan(&bOpenPositions))
	assert.Equal(t, 0, bOpenPositions)
}

// Paper cash is per user: another user's realised PnL, lot cost and pending
// BUYs never move it.
func TestPipeline_PaperCashLedgerIsPerUser(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedAccount(t, p.db, testutil.AccountSeed{UserId: userB, StartingCash: 600})
	closed := testutil.SeedFilledBuy(t, p.db, "ETHUSDT", 1, 100)
	testutil.SeedOutcome(t, p.db, closed, -50, time.Now().UTC()) // A realised -50
	testutil.SeedFilledBuy(t, p.db, "BTCUSDT", 10, 100)          // A lot cost 1000
	testutil.SeedOpenBuy(t, p.db, "SOLUSDT", 5, 100)             // A pending 500
	candidateId := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "XRPUSDT", Side: "BUY", EntryPrice: 100})

	b := p.evaluateFor(candidateId, userB)

	assert.Equal(t, riskevaluate.DecisionApprove, b.Decision, "600 USDT covers B's 500 USDT order")
	var cash, equity float64
	require.NoError(t, p.db.QueryRow(
		`SELECT available_cash, equity FROM portfolio_snapshots WHERE candidate_id = $1 AND user_id = $2`, candidateId, userB).
		Scan(&cash, &equity))
	assert.InDelta(t, 600.0, cash, 1e-9, "B's starting cash, untouched by A")
	assert.InDelta(t, 600.0, equity, 1e-9)
}

// Daily loss and losing streaks are per user.
func TestPipeline_OneUsersLossesDoNotHaltAnother(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedAccount(t, p.db, testutil.AccountSeed{UserId: userB})
	// User A: three losses today, 400 USDT in total (limits: 3 consecutive, 300 daily).
	now := time.Now().UTC()
	for i, loss := range []float64{-100, -150, -150} {
		lot := testutil.SeedFilledBuy(t, p.db, "ETHUSDT", 1, 100)
		testutil.SeedOutcome(t, p.db, lot, loss, now.Add(time.Duration(i)*time.Second))
	}
	candidateId := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "BUY", EntryPrice: 100})

	a := p.evaluateFor(candidateId, testutil.DefaultUserId)
	b := p.evaluateFor(candidateId, userB)

	assert.Equal(t, riskevaluate.DecisionReject, a.Decision, "user A hit their loss limits")
	assert.Equal(t, riskevaluate.DecisionApprove, b.Decision, "user A's losses are not user B's")
}

// A SELL in flight blocks a second SELL for the same user only.
func TestPipeline_PendingSellIsPerUser(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedFilledBuy(t, p.db, "BTCUSDT", 2, 100)
	testutil.SeedFilledBuyForUser(t, p.db, userB, "BTCUSDT", 3, 100)
	sell := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "SELL", EntryPrice: 110})

	a := p.evaluateFor(sell, testutil.DefaultUserId) // approved, not ordered yet
	b := p.evaluateFor(sell, userB)

	assert.Equal(t, riskevaluate.DecisionApprove, a.Decision)
	assert.Equal(t, riskevaluate.DecisionApprove, b.Decision, "user A's pending SELL does not block user B")
}

// Each user's approval gets its own order, even when another user's order for
// the same signal already exists.
func TestPipeline_LaterApprovalOfASharedSignalStillGetsAnOrder(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedAccount(t, p.db, testutil.AccountSeed{UserId: userB})
	candidateId := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "BUY", EntryPrice: 100})
	p.market.set(200, 210, 205) // does not cross 100: orders stay OPEN

	p.evaluateFor(candidateId, testutil.DefaultUserId)
	p.tick() // user A's order
	p.evaluateFor(candidateId, userB)
	p.tick()

	_, status, quantity := p.orderForUser(candidateId, userB)
	assert.Equal(t, "OPEN", status)
	assert.InDelta(t, 5.0, quantity, 1e-9)
}

// Trading disabled: no new decisions or orders, but what is already in flight
// completes, so pausing never strands a trade.
func TestPipeline_TradingDisabledStopsNewTradesButFillsOpenOrders(t *testing.T) {
	p := newPipeline(t)
	testutil.SeedAccount(t, p.db, testutil.AccountSeed{UserId: userB})
	testutil.SeedSubscription(t, p.db, userB, "BTCUSDT", "1hour", time.Now().UTC().Add(-time.Hour))

	// In flight before the pause: an OPEN BUY, an approval not yet ordered, and
	// an open lot the user asks to close.
	openOrderId := testutil.SeedOpenBuyForUser(t, p.db, userB, "ETHUSDT", 1, 100)
	lot := testutil.SeedFilledBuyForUser(t, p.db, userB, "XRPUSDT", 1, 100)
	approved := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "SOLUSDT", Side: "BUY", EntryPrice: 100})
	require.Equal(t, riskevaluate.DecisionApprove, p.evaluateFor(approved, userB).Decision)

	_, err := p.db.Exec(`UPDATE trading_accounts SET trading_enabled = FALSE WHERE user_id = $1`, userB)
	require.NoError(t, err)
	signal := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "BTCUSDT", Side: "BUY", EntryPrice: 100})
	closeRequest := testutil.SeedCloseRequest(t, p.db, userB, lot.OrderId)

	p.market.set(95, 105, 100) // crosses every order at 100
	p.tick()

	assert.Equal(t, 0, p.countForUserAndCandidate("risk_decisions", userB, signal), "no new decision while paused")
	assert.Equal(t, 0, p.countForUserAndCandidate("paper_orders", userB, approved), "no new order while paused")
	var status string
	require.NoError(t, p.db.QueryRow(`SELECT status FROM paper_orders WHERE id = $1`, openOrderId).Scan(&status))
	assert.Equal(t, "FILLED", status, "an order already open still fills")
	requestStatus, _, _ := p.closeRequest(closeRequest)
	assert.Equal(t, "DONE", requestStatus, "close requests are honoured while paused")
}

// Close requests (inserted by trading_api) are processed on the next tick.
func TestPipeline_CloseRequestsAreProcessedOnTick(t *testing.T) {
	p := newPipeline(t)
	mine := testutil.SeedFilledBuy(t, p.db, "BTCUSDT", 5, 100)
	alreadyClosed := testutil.SeedFilledBuy(t, p.db, "ETHUSDT", 1, 100)
	testutil.SeedOutcome(t, p.db, alreadyClosed, 0, time.Now().UTC())
	theirs := testutil.SeedFilledBuyForUser(t, p.db, userB, "SOLUSDT", 1, 100)

	done := testutil.SeedCloseRequest(t, p.db, testutil.DefaultUserId, mine.OrderId)
	notClosable := testutil.SeedCloseRequest(t, p.db, testutil.DefaultUserId, alreadyClosed.OrderId)
	notOwned := testutil.SeedCloseRequest(t, p.db, testutil.DefaultUserId, theirs.OrderId)

	p.market.set(109, 111, 110)
	p.tick()

	status, netPnl, reason := p.closeRequest(done)
	assert.Equal(t, "DONE", status)
	assert.InDelta(t, 50.0, netPnl.Float64, 1e-9, "(110 - 100) × 5")
	assert.Empty(t, reason.String)
	_, orderStatus, _ := p.orderFor(mine.CandidateId)
	assert.Equal(t, "CLOSED", orderStatus)

	status, _, reason = p.closeRequest(notClosable)
	assert.Equal(t, "FAILED", status)
	assert.Equal(t, "position is not open", reason.String)

	status, _, reason = p.closeRequest(notOwned)
	assert.Equal(t, "FAILED", status)
	assert.Equal(t, "position not found", reason.String)
	_, theirStatus, _ := p.orderForUser(theirs.CandidateId, userB)
	assert.Equal(t, "FILLED", theirStatus, "another user's lot is untouched")

	// Processed requests are not picked up again.
	before := p.rowCounts()
	p.tick()
	assert.Equal(t, before, p.rowCounts())
}

// An approval that was never ordered within the candidate age limit (here,
// because the user paused trading) expires: resuming does not trade a stale
// signal, and it stops holding cash and a position slot.
func TestPipeline_ApprovalNotOrderedInTimeExpires(t *testing.T) {
	p := newPipeline(t)
	stale := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{
		Symbol: "BTCUSDT", Side: "BUY", EntryPrice: 100, CreatedAt: time.Now().UTC().Add(-time.Hour),
	})
	testutil.SeedDecision(t, p.db, stale, riskevaluate.DecisionApprove, 500) // approved while paused, never ordered

	p.market.set(95, 105, 100)
	p.tick() // trading enabled again

	assert.Equal(t, 0, p.countForUserAndCandidate("paper_orders", testutil.DefaultUserId, stale), "a stale approval is not ordered")

	fresh := testutil.SeedCandidate(t, p.db, testutil.CandidateSeed{Symbol: "ETHUSDT", Side: "BUY", EntryPrice: 100})
	p.evaluateFor(fresh, testutil.DefaultUserId)
	var cash float64
	var openPositions int
	require.NoError(t, p.db.QueryRow(
		`SELECT available_cash, open_positions FROM portfolio_snapshots WHERE candidate_id = $1`, fresh).
		Scan(&cash, &openPositions))
	assert.InDelta(t, 10_000.0, cash, 1e-9, "the expired approval no longer reserves cash")
	assert.Equal(t, 0, openPositions, "nor a position slot")
}
