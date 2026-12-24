package ordercreate_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ordercreate "trading_bot/internal/application/order/create"
	"trading_bot/tests/testutil"
)

func runCreate(t *testing.T, db *sql.DB) {
	t.Helper()
	h := ordercreate.NewHandler(db, 15*time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := h.Handle(context.Background(), ordercreate.Command{})
	require.NoError(t, err)
}

func TestHandle_ApprovedDecision_CreatesOpenOrderSizedFromDecision(t *testing.T) {
	db := testutil.Postgres(t)
	candidateId := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Side: "BUY", EntryPrice: 200})
	decisionId := testutil.SeedDecision(t, db, candidateId, "APPROVE", 500)

	runCreate(t, db)

	var gotDecisionId, side, status string
	var quantity, fillPrice float64
	require.NoError(t, db.QueryRow(`
		SELECT risk_decision_id, side, status, quantity, fill_price
		FROM paper_orders WHERE candidate_id = $1`, candidateId).
		Scan(&gotDecisionId, &side, &status, &quantity, &fillPrice))
	assert.Equal(t, decisionId, gotDecisionId)
	assert.Equal(t, "BUY", side)
	assert.Equal(t, "OPEN", status)
	assert.InDelta(t, 2.5, quantity, 1e-9, "500 USDT / 200")
	assert.Equal(t, 200.0, fillPrice, "order price is the candidate's entry price")
}

func TestHandle_RejectedDecision_CreatesNoOrder(t *testing.T) {
	db := testutil.Postgres(t)
	candidateId := testutil.SeedCandidate(t, db, testutil.CandidateSeed{})
	testutil.SeedDecision(t, db, candidateId, "REJECT", 0)

	runCreate(t, db)

	assert.Equal(t, 0, testutil.CountRows(t, db, "paper_orders"))
}

func TestHandle_RunTwice_CreatesOneOrder(t *testing.T) {
	db := testutil.Postgres(t)
	candidateId := testutil.SeedCandidate(t, db, testutil.CandidateSeed{})
	testutil.SeedDecision(t, db, candidateId, "APPROVE", 500)

	runCreate(t, db)
	runCreate(t, db)

	assert.Equal(t, 1, testutil.CountRows(t, db, "paper_orders"))
}

func TestHandle_ApprovedSell_QuantityIsAllOpenLotsOnSymbol(t *testing.T) {
	db := testutil.Postgres(t)
	testutil.SeedFilledBuy(t, db, "BTCUSDT", 2, 100)
	testutil.SeedFilledBuy(t, db, "BTCUSDT", 3, 100)
	testutil.SeedFilledBuy(t, db, "ETHUSDT", 7, 50) // other symbol: not sold
	candidateId := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Side: "SELL", EntryPrice: 120})
	testutil.SeedDecision(t, db, candidateId, "APPROVE", 240) // 240 / 120 = 2: the size formula must not be used for SELL

	runCreate(t, db)

	var side, status string
	var quantity float64
	require.NoError(t, db.QueryRow(`SELECT side, status, quantity FROM paper_orders WHERE candidate_id = $1`, candidateId).
		Scan(&side, &status, &quantity))
	assert.Equal(t, "SELL", side)
	assert.Equal(t, "OPEN", status)
	assert.Equal(t, 5.0, quantity, "2 + 3 BTCUSDT lots")
}
