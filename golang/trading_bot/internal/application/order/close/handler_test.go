package orderclose_test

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

// closeCmd closes an order as the default user.
func closeCmd(paperOrderId string) orderclose.Command {
	return orderclose.Command{PaperOrderId: paperOrderId, UserId: testutil.DefaultUserId}
}

func newHandler(db *sql.DB, exitPrice float64) interface {
	Handle(context.Context, orderclose.Command) (orderclose.Result, error)
} {
	return orderclose.NewHandler(db, priceSource(exitPrice), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestHandle_BuyClosedAtProfit_WritesOutcomeAndClosesLot(t *testing.T) {
	db := testutil.Postgres(t)
	seed := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)

	result, err := newHandler(db, 110).Handle(context.Background(), closeCmd(seed.OrderId))

	require.NoError(t, err)
	assert.InDelta(t, 20.0, result.NetPnL, 1e-9, "(110 - 100) × 2")

	var candidateId, fillId, closeReason string
	var exitOrderId sql.NullString
	var entry, exit, qty, gross, net float64
	require.NoError(t, db.QueryRow(`
		SELECT candidate_id, paper_fill_id, entry_price, exit_price, quantity, gross_pnl, net_pnl,
		       close_reason, exit_paper_order_id
		FROM trade_outcomes`).Scan(&candidateId, &fillId, &entry, &exit, &qty, &gross, &net, &closeReason, &exitOrderId))
	assert.Equal(t, seed.CandidateId, candidateId)
	assert.Equal(t, seed.FillId, fillId)
	assert.Equal(t, 100.0, entry)
	assert.Equal(t, 110.0, exit)
	assert.Equal(t, 2.0, qty)
	assert.InDelta(t, 20.0, gross, 1e-9)
	assert.InDelta(t, 20.0, net, 1e-9, "fees are zero")
	assert.Equal(t, "MANUAL", closeReason)
	assert.False(t, exitOrderId.Valid, "a manual close has no exit order")

	var posQty float64
	var closedAt sql.NullTime
	require.NoError(t, db.QueryRow(`SELECT quantity, closed_at FROM positions WHERE paper_order_id = $1`, seed.OrderId).
		Scan(&posQty, &closedAt))
	assert.True(t, closedAt.Valid, "the lot is closed")
	assert.Equal(t, 2.0, posQty, "a closed lot keeps its quantity for history")
}

func TestHandle_BuyClosedAtLoss_NegativePnL(t *testing.T) {
	db := testutil.Postgres(t)
	seed := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)

	result, err := newHandler(db, 90).Handle(context.Background(), closeCmd(seed.OrderId))

	require.NoError(t, err)
	assert.InDelta(t, -20.0, result.NetPnL, 1e-9)
}

// Another user's order looks exactly like one that does not exist.
func TestHandle_AnotherUsersOrder_ReturnsErrOrderNotFoundAndLeavesItOpen(t *testing.T) {
	db := testutil.Postgres(t)
	seed := testutil.SeedFilledBuyForUser(t, db, "user-b", "BTCUSDT", 2, 100)

	_, err := newHandler(db, 110).Handle(context.Background(),
		closeCmd(seed.OrderId))

	assert.True(t, errors.Is(err, orderclose.ErrOrderNotFound), "got %v", err)
	assert.Equal(t, 0, testutil.CountRows(t, db, "trade_outcomes"))
	var status string
	require.NoError(t, db.QueryRow(`SELECT status FROM paper_orders WHERE id = $1`, seed.OrderId).Scan(&status))
	assert.Equal(t, "FILLED", status)
}

func TestHandle_UnknownOrder_ReturnsErrOrderNotFound(t *testing.T) {
	db := testutil.Postgres(t)

	_, err := newHandler(db, 110).Handle(context.Background(), closeCmd("does-not-exist"))

	assert.True(t, errors.Is(err, orderclose.ErrOrderNotFound), "got %v", err)
	assert.Equal(t, 0, testutil.CountRows(t, db, "trade_outcomes"))
}

// Bug 3: an order could be closed repeatedly, writing a new outcome each time.
func TestHandle_CloseTwice_SecondReturnsErrOrderNotClosable(t *testing.T) {
	db := testutil.Postgres(t)
	seed := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	h := newHandler(db, 110)

	_, err := h.Handle(context.Background(), closeCmd(seed.OrderId))
	require.NoError(t, err)

	_, err = h.Handle(context.Background(), closeCmd(seed.OrderId))

	assert.True(t, errors.Is(err, orderclose.ErrOrderNotClosable), "got %v", err)
	assert.Equal(t, 1, testutil.CountRows(t, db, "trade_outcomes"))
	assert.Equal(t, "CLOSED", orderStatus(t, db, seed.OrderId))
}

// All callers pass the FILLED pre-check together; only the conditional claim
// inside the transaction stops the second close.
func TestHandle_ConcurrentCloses_ExactlyOneSucceeds(t *testing.T) {
	db := testutil.Postgres(t)
	seed := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	const callers = 8
	// Every caller has passed the FILLED pre-check once it reaches the price
	// fetch; holding them there until all arrive forces the race onto the claim.
	barrier := &barrierCandles{inner: priceSource(110)}
	barrier.arrived.Add(callers)
	h := orderclose.NewHandler(db, barrier, slog.New(slog.NewTextHandler(io.Discard, nil)))

	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = h.Handle(context.Background(), closeCmd(seed.OrderId))
		}()
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		assert.True(t, errors.Is(err, orderclose.ErrOrderNotClosable), "got %v", err)
	}
	assert.Equal(t, 1, succeeded)
	assert.Equal(t, 1, testutil.CountRows(t, db, "trade_outcomes"))
}

func TestHandle_OpenOrder_ReturnsErrOrderNotClosable(t *testing.T) {
	db := testutil.Postgres(t)
	candidateId := testutil.SeedCandidate(t, db, testutil.CandidateSeed{})
	decisionId := testutil.SeedDecision(t, db, candidateId, "APPROVE", 200)
	orderId := testutil.SeedOrder(t, db, testutil.OrderSeed{
		CandidateId: candidateId, RiskDecisionId: decisionId, Quantity: 2, FillPrice: 100,
	})

	_, err := newHandler(db, 110).Handle(context.Background(), closeCmd(orderId))

	assert.True(t, errors.Is(err, orderclose.ErrOrderNotClosable), "got %v", err)
	assert.Equal(t, "OPEN", orderStatus(t, db, orderId))
	assert.Equal(t, 0, testutil.CountRows(t, db, "trade_outcomes"))
}

// SELL orders are exits: their fill closes lots, so there is nothing to close.
func TestHandle_FilledSellOrder_ReturnsErrOrderNotClosable(t *testing.T) {
	db := testutil.Postgres(t)
	candidateId := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Side: "SELL"})
	decisionId := testutil.SeedDecision(t, db, candidateId, "APPROVE", 200)
	orderId := testutil.SeedOrder(t, db, testutil.OrderSeed{
		CandidateId: candidateId, RiskDecisionId: decisionId, Side: "SELL", Quantity: 2, FillPrice: 100, Status: "FILLED",
	})

	_, err := newHandler(db, 110).Handle(context.Background(), closeCmd(orderId))

	assert.True(t, errors.Is(err, orderclose.ErrOrderNotClosable), "got %v", err)
	assert.Equal(t, 0, testutil.CountRows(t, db, "trade_outcomes"))
}

// Bug 2: closing one order used to zero every position on the symbol.
func TestHandle_TwoLotsOnSymbol_ClosingOneLeavesTheOtherOpen(t *testing.T) {
	db := testutil.Postgres(t)
	first := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	second := testutil.SeedFilledBuy(t, db, "BTCUSDT", 3, 105)

	_, err := newHandler(db, 110).Handle(context.Background(), closeCmd(first.OrderId))
	require.NoError(t, err)

	assert.True(t, lotClosed(t, db, first.OrderId))
	assert.False(t, lotClosed(t, db, second.OrderId), "the other lot on BTCUSDT stays open")
	assert.Equal(t, "FILLED", orderStatus(t, db, second.OrderId))
}

// barrierCandles blocks each caller until arrived reaches zero.
type barrierCandles struct {
	inner   testutil.StaticCandles
	arrived sync.WaitGroup
}

func (b *barrierCandles) GetClosedCandles(ctx context.Context, symbol, timeframe string, limit int) ([]marketdata.Candle, error) {
	b.arrived.Done()
	b.arrived.Wait()
	return b.inner.GetClosedCandles(ctx, symbol, timeframe, limit)
}

func orderStatus(t *testing.T, db *sql.DB, orderId string) string {
	t.Helper()
	var status string
	require.NoError(t, db.QueryRow(`SELECT status FROM paper_orders WHERE id = $1`, orderId).Scan(&status))
	return status
}

func lotClosed(t *testing.T, db *sql.DB, orderId string) bool {
	t.Helper()
	var closedAt sql.NullTime
	require.NoError(t, db.QueryRow(`SELECT closed_at FROM positions WHERE paper_order_id = $1`, orderId).Scan(&closedAt))
	return closedAt.Valid
}

// A close made for a close request completes that request in the same
// transaction, so the two can never disagree. A request that is no longer
// pending cannot close the lot.
func TestHandle_ForACloseRequest_CompletesItAtomically(t *testing.T) {
	db := testutil.Postgres(t)
	pending := testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	pendingId := testutil.SeedCloseRequest(t, db, testutil.DefaultUserId, pending.OrderId)
	settled := testutil.SeedFilledBuy(t, db, "ETHUSDT", 1, 100)
	settledId := testutil.SeedCloseRequest(t, db, testutil.DefaultUserId, settled.OrderId)
	_, err := db.Exec(`UPDATE close_requests SET status = 'FAILED' WHERE id = $1`, settledId)
	require.NoError(t, err)
	h := newHandler(db, 110)

	_, err = h.Handle(context.Background(), orderclose.Command{
		PaperOrderId: pending.OrderId, UserId: testutil.DefaultUserId, CloseRequestId: pendingId})
	require.NoError(t, err)
	_, err = h.Handle(context.Background(), orderclose.Command{
		PaperOrderId: settled.OrderId, UserId: testutil.DefaultUserId, CloseRequestId: settledId})

	var status string
	var netPnl sql.NullFloat64
	require.NoError(t, db.QueryRow(`SELECT status, net_pnl FROM close_requests WHERE id = $1`, pendingId).Scan(&status, &netPnl))
	assert.Equal(t, "DONE", status)
	assert.InDelta(t, 20.0, netPnl.Float64, 1e-9)

	assert.True(t, errors.Is(err, orderclose.ErrCloseRequestNotPending), "got %v", err)
	require.NoError(t, db.QueryRow(`SELECT status FROM paper_orders WHERE id = $1`, settled.OrderId).Scan(&status))
	assert.Equal(t, "FILLED", status, "the close rolled back with the request")
	assert.Equal(t, 1, testutil.CountRows(t, db, "trade_outcomes"))
}
