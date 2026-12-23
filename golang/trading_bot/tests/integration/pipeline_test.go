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
}

func newPipeline(t *testing.T) *pipeline {
	t.Helper()
	db := testutil.Postgres(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := &market{}
	queries := generated.New(db)
	evaluate := riskevaluate.NewHandler(db, riskevaluate.NewHardRiskGate(), riskevaluate.DefaultLimits(), 10_000, logger)
	return &pipeline{
		t: t, db: db, market: m,
		evaluate: evaluate,
		sweep:    risksweep.NewHandler(queries, evaluate, 15*time.Minute, logger),
		create:   ordercreate.NewHandler(db, logger),
		fill:     orderfill.NewHandler(db, m, logger),
		mark:     positionmark.NewHandler(queries, m, logger),
		close:    orderclose.NewHandler(db, m, logger),
	}
}

// signal persists a candidate and evaluates it inline, as runPipeline does
// after candidatetrade/find.
func (p *pipeline) signal(symbol, side string, entry float64) (string, riskevaluate.Result) {
	p.t.Helper()
	candidateId := testutil.SeedCandidate(p.t, p.db, testutil.CandidateSeed{Symbol: symbol, Side: side, EntryPrice: entry})
	result, err := p.evaluate.Handle(context.Background(), riskevaluate.Command{TradeId: candidateId})
	require.NoError(p.t, err)
	return candidateId, result
}

// tick runs the once-per-tick handlers in runPipeline's order.
func (p *pipeline) tick() {
	p.t.Helper()
	ctx := context.Background()
	_, err := p.sweep.Handle(ctx, risksweep.Command{})
	require.NoError(p.t, err)
	_, err = p.create.Handle(ctx, ordercreate.Command{})
	require.NoError(p.t, err)
	_, err = p.fill.Handle(ctx, orderfill.Command{})
	require.NoError(p.t, err)
	_, err = p.mark.Handle(ctx, positionmark.Command{})
	require.NoError(p.t, err)
}

func (p *pipeline) orderFor(candidateId string) (id, status string, quantity float64) {
	p.t.Helper()
	require.NoError(p.t, p.db.QueryRow(`SELECT id, status, quantity FROM paper_orders WHERE candidate_id = $1`, candidateId).
		Scan(&id, &status, &quantity))
	return id, status, quantity
}

var journalTables = []string{
	"candidate_trades", "portfolio_snapshots", "risk_contexts", "risk_decisions",
	"paper_orders", "paper_fills", "positions", "trade_outcomes",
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
	result, err := p.close.Handle(ctx, orderclose.Command{PaperOrderId: orderId})
	require.NoError(t, err)
	assert.InDelta(t, 50.0, result.NetPnL, 1e-9, "(110 - 100) × 5")

	_, status, _ = p.orderFor(candidateId)
	assert.Equal(t, "CLOSED", status)

	// Re-running every handler adds nothing.
	before := p.rowCounts()
	p.tick()
	again, err := p.evaluate.Handle(ctx, riskevaluate.Command{TradeId: candidateId})
	require.NoError(t, err)
	assert.Equal(t, decision, again)
	_, err = p.close.Handle(ctx, orderclose.Command{PaperOrderId: orderId})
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
	_, err := p.evaluate.Handle(ctx, riskevaluate.Command{TradeId: sellId})
	require.NoError(t, err)
	assert.Equal(t, before, p.rowCounts())
}
