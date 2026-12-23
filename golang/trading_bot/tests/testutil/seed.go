package testutil

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"trading_bot/internal/database/generated"
)

// Seed helpers insert journal rows directly, so a handler test can start from any
// point in the lifecycle without running the upstream handlers. Each returns the
// new row's Id.

// CandidateSeed describes a candidate_trades row. Zero values get sensible defaults.
type CandidateSeed struct {
	Symbol     string    // default BTCUSDT
	Timeframe  string    // default 1hour
	Side       string    // default BUY
	EntryPrice float64   // default 100
	CreatedAt  time.Time // default now
}

func SeedCandidate(t *testing.T, db *sql.DB, s CandidateSeed) string {
	t.Helper()
	if s.Symbol == "" {
		s.Symbol = "BTCUSDT"
	}
	if s.Timeframe == "" {
		s.Timeframe = "1hour"
	}
	if s.Side == "" {
		s.Side = "BUY"
	}
	if s.EntryPrice == 0 {
		s.EntryPrice = 100
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	id := newId()
	_, err := generated.New(db).InsertCandidateTrade(context.Background(), generated.InsertCandidateTradeParams{
		Id:              id,
		Symbol:          s.Symbol,
		Timeframe:       s.Timeframe,
		Side:            s.Side,
		EntryPrice:      s.EntryPrice,
		StrategyName:    "RSI_DIVERGENCE",
		StrategyVersion: "1.0.0",
		Reasons:         []string{"RSI_BULLISH_DIVERGENCE"},
		Score:           65,
		IdempotencyKey:  id, // unique per seed
		CreatedAt:       s.CreatedAt,
	})
	must(t, err, "seeding candidate")
	return id
}

// SeedDecision inserts the portfolio_snapshot → risk_context → risk_decision chain
// for candidateId and returns the decision Id.
func SeedDecision(t *testing.T, db *sql.DB, candidateId, decision string, positionSize float64) string {
	t.Helper()
	ctx := context.Background()
	q := generated.New(db)
	now := time.Now().UTC()

	snapshotId := newId()
	must(t, q.InsertPortfolioSnapshot(ctx, generated.InsertPortfolioSnapshotParams{
		Id: snapshotId, CandidateId: candidateId, CapturedAt: now,
	}), "seeding portfolio snapshot")

	contextId := newId()
	must(t, q.InsertRiskContext(ctx, generated.InsertRiskContextParams{
		Id: contextId, CandidateId: candidateId, PortfolioSnapshotId: snapshotId, GeneratedAt: now, RawJson: "{}",
	}), "seeding risk context")

	decisionId := newId()
	must(t, q.InsertRiskDecision(ctx, generated.InsertRiskDecisionParams{
		Id: decisionId, CandidateId: candidateId, RiskContextId: contextId,
		Decision: decision, PositionSize: positionSize, Reasons: []string{}, CreatedAt: now,
	}), "seeding risk decision")
	return decisionId
}

// OrderSeed describes a paper_orders row.
type OrderSeed struct {
	CandidateId    string
	RiskDecisionId string
	Symbol         string // default BTCUSDT
	Side           string // default BUY
	Quantity       float64
	FillPrice      float64
	Status         string    // default OPEN
	CreatedAt      time.Time // default now
}

func SeedOrder(t *testing.T, db *sql.DB, s OrderSeed) string {
	t.Helper()
	if s.Symbol == "" {
		s.Symbol = "BTCUSDT"
	}
	if s.Side == "" {
		s.Side = "BUY"
	}
	if s.Status == "" {
		s.Status = "OPEN"
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	id := newId()
	must(t, generated.New(db).InsertPaperOrder(context.Background(), generated.InsertPaperOrderParams{
		Id: id, CandidateId: s.CandidateId, RiskDecisionId: s.RiskDecisionId,
		Symbol: s.Symbol, Side: s.Side, Quantity: s.Quantity, FillPrice: s.FillPrice,
		Status: s.Status, CreatedAt: s.CreatedAt, UpdatedAt: s.CreatedAt,
	}), "seeding paper order")
	return id
}

func SeedFill(t *testing.T, db *sql.DB, candidateId, orderId string, quantity, price float64) string {
	t.Helper()
	id := newId()
	must(t, generated.New(db).InsertPaperFill(context.Background(), generated.InsertPaperFillParams{
		Id: id, CandidateId: candidateId, PaperOrderId: orderId,
		Quantity: quantity, Price: price, ExecutedAt: time.Now().UTC(),
	}), "seeding paper fill")
	return id
}

// SeedPosition inserts an open lot for the filled order orderId.
func SeedPosition(t *testing.T, db *sql.DB, candidateId, orderId, symbol string, quantity, price float64) string {
	t.Helper()
	id := newId()
	now := time.Now().UTC()
	must(t, generated.New(db).InsertPosition(context.Background(), generated.InsertPositionParams{
		Id: id, CandidateId: candidateId, PaperOrderId: orderId, Symbol: symbol, Asset: symbol,
		Quantity: quantity, AvgEntryPrice: price, CurrentPrice: price, CreatedAt: now, UpdatedAt: now,
	}), "seeding position")
	return id
}

func SeedBalance(t *testing.T, db *sql.DB, asset string, available float64) {
	t.Helper()
	must(t, generated.New(db).UpsertAccountBalance(context.Background(), generated.UpsertAccountBalanceParams{
		Id: newId(), Asset: asset, Total: available, Available: available, UpdatedAt: time.Now().UTC(),
	}), "seeding balance")
}

// SeedOpenBuy inserts an OPEN BUY order (with its candidate and decision) for
// quantity × price notional, and returns the order Id.
func SeedOpenBuy(t *testing.T, db *sql.DB, symbol string, quantity, price float64) string {
	t.Helper()
	candidateId := SeedCandidate(t, db, CandidateSeed{Symbol: symbol, Side: "BUY", EntryPrice: price})
	decisionId := SeedDecision(t, db, candidateId, "APPROVE", quantity*price)
	return SeedOrder(t, db, OrderSeed{
		CandidateId: candidateId, RiskDecisionId: decisionId, Symbol: symbol, Side: "BUY",
		Quantity: quantity, FillPrice: price,
	})
}

// FilledOrderSeed is the full chain a FILLED BUY order has: candidate, decision, order, fill, position.
type FilledOrderSeed struct {
	CandidateId string
	OrderId     string
	FillId      string
}

func SeedFilledBuy(t *testing.T, db *sql.DB, symbol string, quantity, price float64) FilledOrderSeed {
	t.Helper()
	candidateId := SeedCandidate(t, db, CandidateSeed{Symbol: symbol, Side: "BUY", EntryPrice: price})
	decisionId := SeedDecision(t, db, candidateId, "APPROVE", quantity*price)
	orderId := SeedOrder(t, db, OrderSeed{
		CandidateId: candidateId, RiskDecisionId: decisionId, Symbol: symbol, Side: "BUY",
		Quantity: quantity, FillPrice: price, Status: "FILLED",
	})
	fillId := SeedFill(t, db, candidateId, orderId, quantity, price)
	SeedPosition(t, db, candidateId, orderId, symbol, quantity, price)
	return FilledOrderSeed{CandidateId: candidateId, OrderId: orderId, FillId: fillId}
}

// SeedOutcome closes the lot of a filled BUY (order → CLOSED, lot closed) and
// records a manual trade outcome with the given net PnL at closedAt.
func SeedOutcome(t *testing.T, db *sql.DB, seed FilledOrderSeed, netPnl float64, closedAt time.Time) {
	t.Helper()
	ctx := context.Background()
	q := generated.New(db)
	_, err := q.ClaimFilledOrder(ctx, generated.ClaimFilledOrderParams{Id: seed.OrderId, UpdatedAt: closedAt})
	must(t, err, "seeding outcome: closing order")
	must(t, q.ClosePositionByOrderId(ctx, generated.ClosePositionByOrderIdParams{
		PaperOrderId: seed.OrderId, ClosedAt: closedAt,
	}), "seeding outcome: closing lot")
	must(t, q.InsertTradeOutcome(ctx, generated.InsertTradeOutcomeParams{
		Id: newId(), CandidateId: seed.CandidateId, PaperFillId: seed.FillId,
		GrossPnl: netPnl, NetPnl: netPnl, ClosedAt: closedAt, CloseReason: "MANUAL",
	}), "seeding outcome")
}

func must(t *testing.T, err error, what string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func newId() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
