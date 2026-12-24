package testutil

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"testing"
	"time"

	riskevaluate "trading_bot/internal/application/risk/evaluate"
	"trading_bot/internal/database/generated"
	"trading_bot/pkg/credentials"
)

// Seed helpers insert journal rows directly, so a handler test can start from any
// point in the lifecycle without running the upstream handlers. Each returns the
// new row's Id. Account-level rows belong to DefaultUserId; use the ForUser
// variants (or the UserId field) for a second user.

// DefaultUserId owns every account-level row a seed helper writes unless told otherwise.
const DefaultUserId = "user-a"

// AccountSeed describes a trading account with its risk limits.
type AccountSeed struct {
	UserId          string                   // default DefaultUserId
	StartingCash    float64                  // default 10,000
	Limits          *riskevaluate.RiskLimits // default riskevaluate.DefaultLimits()
	TradingDisabled bool
}

// SeedAccount inserts a trading account and its risk limits.
func SeedAccount(t *testing.T, db *sql.DB, s AccountSeed) {
	t.Helper()
	if s.UserId == "" {
		s.UserId = DefaultUserId
	}
	if s.StartingCash == 0 {
		s.StartingCash = 10_000
	}
	limits := riskevaluate.DefaultLimits()
	if s.Limits != nil {
		limits = *s.Limits
	}
	ctx := context.Background()
	q := generated.New(db)
	now := time.Now().UTC()
	_, err := q.InsertTradingAccountIfMissing(ctx, generated.InsertTradingAccountIfMissingParams{
		UserId: s.UserId, StartingCashUsdt: s.StartingCash, CreatedAt: now,
	})
	must(t, err, "seeding trading account")
	if s.TradingDisabled {
		_, err = db.Exec(`UPDATE trading_accounts SET trading_enabled = FALSE WHERE user_id = $1`, s.UserId)
		must(t, err, "pausing trading account")
	}
	must(t, q.InsertRiskLimits(ctx, limits.InsertParams(s.UserId, now)), "seeding risk limits")
}

// SeedSubscription subscribes userId to a symbol and timeframe from createdAt.
func SeedSubscription(t *testing.T, db *sql.DB, userId, symbol, timeframe string, createdAt time.Time) {
	t.Helper()
	ensureAccount(t, db, userId)
	_, err := db.Exec(`
		INSERT INTO symbol_subscriptions (user_id, symbol, timeframe, created_at)
		VALUES ($1, $2, $3, $4)`, userId, symbol, timeframe, createdAt)
	must(t, err, "seeding subscription")
}

// SeedCloseRequest inserts a PENDING close request, as trading_api would, and returns its Id.
func SeedCloseRequest(t *testing.T, db *sql.DB, userId, paperOrderId string) string {
	t.Helper()
	ensureAccount(t, db, userId)
	id := newId()
	_, err := db.Exec(`
		INSERT INTO close_requests (id, user_id, paper_order_id, status, created_at)
		VALUES ($1, $2, $3, 'PENDING', $4)`, id, userId, paperOrderId, time.Now().UTC())
	must(t, err, "seeding close request")
	return id
}

// ensureAccount gives userId a default account if it has none, so seeding
// account-level rows never needs an explicit SeedAccount first.
func ensureAccount(t *testing.T, db *sql.DB, userId string) {
	t.Helper()
	var exists bool
	must(t, db.QueryRow(`SELECT EXISTS (SELECT 1 FROM trading_accounts WHERE user_id = $1)`, userId).Scan(&exists),
		"checking trading account")
	if !exists {
		SeedAccount(t, db, AccountSeed{UserId: userId})
	}
}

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
// for candidateId and DefaultUserId, and returns the decision Id.
func SeedDecision(t *testing.T, db *sql.DB, candidateId, decision string, positionSize float64) string {
	t.Helper()
	return SeedDecisionForUser(t, db, DefaultUserId, candidateId, decision, positionSize)
}

func SeedDecisionForUser(t *testing.T, db *sql.DB, userId, candidateId, decision string, positionSize float64) string {
	t.Helper()
	ensureAccount(t, db, userId)
	ctx := context.Background()
	q := generated.New(db)
	now := time.Now().UTC()

	snapshotId := newId()
	must(t, q.InsertPortfolioSnapshot(ctx, generated.InsertPortfolioSnapshotParams{
		Id: snapshotId, UserId: userId, CandidateId: candidateId, CapturedAt: now,
	}), "seeding portfolio snapshot")

	contextId := newId()
	must(t, q.InsertRiskContext(ctx, generated.InsertRiskContextParams{
		Id: contextId, UserId: userId, CandidateId: candidateId, PortfolioSnapshotId: snapshotId, GeneratedAt: now, RawJson: "{}",
	}), "seeding risk context")

	decisionId := newId()
	must(t, q.InsertRiskDecision(ctx, generated.InsertRiskDecisionParams{
		Id: decisionId, UserId: userId, CandidateId: candidateId, RiskContextId: contextId,
		Decision: decision, PositionSize: positionSize, Reasons: []string{}, CreatedAt: now,
	}), "seeding risk decision")
	return decisionId
}

// OrderSeed describes a paper_orders row.
type OrderSeed struct {
	UserId         string // default DefaultUserId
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
	if s.UserId == "" {
		s.UserId = DefaultUserId
	}
	ensureAccount(t, db, s.UserId)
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
		Id: id, UserId: s.UserId, CandidateId: s.CandidateId, RiskDecisionId: s.RiskDecisionId,
		Symbol: s.Symbol, Side: s.Side, Quantity: s.Quantity, FillPrice: s.FillPrice,
		Status: s.Status, CreatedAt: s.CreatedAt, UpdatedAt: s.CreatedAt,
	}), "seeding paper order")
	return id
}

func SeedFill(t *testing.T, db *sql.DB, candidateId, orderId string, quantity, price float64) string {
	t.Helper()
	return seedFill(t, db, DefaultUserId, candidateId, orderId, quantity, price)
}

func seedFill(t *testing.T, db *sql.DB, userId, candidateId, orderId string, quantity, price float64) string {
	t.Helper()
	id := newId()
	must(t, generated.New(db).InsertPaperFill(context.Background(), generated.InsertPaperFillParams{
		Id: id, UserId: userId, CandidateId: candidateId, PaperOrderId: orderId,
		Quantity: quantity, Price: price, ExecutedAt: time.Now().UTC(),
	}), "seeding paper fill")
	return id
}

// SeedPosition inserts an open lot for the filled order orderId.
func SeedPosition(t *testing.T, db *sql.DB, candidateId, orderId, symbol string, quantity, price float64) string {
	t.Helper()
	return seedPosition(t, db, DefaultUserId, candidateId, orderId, symbol, quantity, price)
}

func seedPosition(t *testing.T, db *sql.DB, userId, candidateId, orderId, symbol string, quantity, price float64) string {
	t.Helper()
	id := newId()
	now := time.Now().UTC()
	must(t, generated.New(db).InsertPosition(context.Background(), generated.InsertPositionParams{
		Id: id, UserId: userId, CandidateId: candidateId, PaperOrderId: orderId, Symbol: symbol, Asset: symbol,
		Quantity: quantity, AvgEntryPrice: price, CurrentPrice: price, CreatedAt: now, UpdatedAt: now,
	}), "seeding position")
	return id
}

// SeedBalance journals one real exchange balance for userId.
func SeedBalance(t *testing.T, db *sql.DB, userId, asset string, total float64) {
	t.Helper()
	ensureAccount(t, db, userId)
	must(t, generated.New(db).InsertAccountBalance(context.Background(), generated.InsertAccountBalanceParams{
		Id: newId(), UserId: userId, Asset: asset, Total: total, Available: total, UpdatedAt: time.Now().UTC(),
	}), "seeding balance")
}

// SeedCredentials stores KuCoin credentials for userId, sealed with cipher as
// trading_api would. apiKey identifies the account to a fake exchange; secret
// and passphrase are derived from it.
func SeedCredentials(t *testing.T, db *sql.DB, cipher *credentials.Cipher, userId, apiKey string) {
	t.Helper()
	ensureAccount(t, db, userId)
	sealed, err := cipher.SealKeys(credentials.Keys{APIKey: apiKey, APISecret: apiKey + "-secret", Passphrase: apiKey + "-passphrase"})
	must(t, err, "sealing credentials")
	_, err = db.Exec(`
		INSERT INTO exchange_credentials (user_id, api_key_enc, api_secret_enc, passphrase_enc, key_version, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		userId, sealed.APIKey, sealed.APISecret, sealed.Passphrase, sealed.KeyVersion, time.Now().UTC())
	must(t, err, "seeding credentials")
}

// SeedOpenBuy inserts an OPEN BUY order (with its candidate and decision) for
// quantity × price notional, and returns the order Id.
func SeedOpenBuy(t *testing.T, db *sql.DB, symbol string, quantity, price float64) string {
	t.Helper()
	return SeedOpenBuyForUser(t, db, DefaultUserId, symbol, quantity, price)
}

func SeedOpenBuyForUser(t *testing.T, db *sql.DB, userId, symbol string, quantity, price float64) string {
	t.Helper()
	candidateId := SeedCandidate(t, db, CandidateSeed{Symbol: symbol, Side: "BUY", EntryPrice: price})
	decisionId := SeedDecisionForUser(t, db, userId, candidateId, "APPROVE", quantity*price)
	return SeedOrder(t, db, OrderSeed{
		UserId: userId, CandidateId: candidateId, RiskDecisionId: decisionId, Symbol: symbol, Side: "BUY",
		Quantity: quantity, FillPrice: price,
	})
}

// FilledOrderSeed is the full chain a FILLED BUY order has: candidate, decision, order, fill, position.
type FilledOrderSeed struct {
	UserId      string
	CandidateId string
	OrderId     string
	FillId      string
}

func SeedFilledBuy(t *testing.T, db *sql.DB, symbol string, quantity, price float64) FilledOrderSeed {
	t.Helper()
	return SeedFilledBuyForUser(t, db, DefaultUserId, symbol, quantity, price)
}

func SeedFilledBuyForUser(t *testing.T, db *sql.DB, userId, symbol string, quantity, price float64) FilledOrderSeed {
	t.Helper()
	candidateId := SeedCandidate(t, db, CandidateSeed{Symbol: symbol, Side: "BUY", EntryPrice: price})
	decisionId := SeedDecisionForUser(t, db, userId, candidateId, "APPROVE", quantity*price)
	orderId := SeedOrder(t, db, OrderSeed{
		UserId: userId, CandidateId: candidateId, RiskDecisionId: decisionId, Symbol: symbol, Side: "BUY",
		Quantity: quantity, FillPrice: price, Status: "FILLED",
	})
	fillId := seedFill(t, db, userId, candidateId, orderId, quantity, price)
	seedPosition(t, db, userId, candidateId, orderId, symbol, quantity, price)
	return FilledOrderSeed{UserId: userId, CandidateId: candidateId, OrderId: orderId, FillId: fillId}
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
		Id: newId(), UserId: seed.UserId, CandidateId: seed.CandidateId, PaperFillId: seed.FillId,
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
