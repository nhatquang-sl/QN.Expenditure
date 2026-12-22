package riskevaluate_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	riskevaluate "trading_bot/internal/application/risk/evaluate"
	"trading_bot/tests/testutil"
)

func newHandler(t *testing.T) (riskevaluateHandler, *testDB) {
	t.Helper()
	db := testutil.Postgres(t)
	h := riskevaluate.NewHandler(db, riskevaluate.NewHardRiskGate(), riskevaluate.DefaultLimits(),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	return h, &testDB{t: t, db: db}
}

func TestHandle_Approve_JournalsSnapshotContextAndDecision(t *testing.T) {
	h, tdb := newHandler(t)
	testutil.SeedBalance(t, tdb.db, "USDT", 1000)
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "BUY"})

	result, err := h.Handle(context.Background(), riskevaluate.Command{TradeId: candidateId})

	require.NoError(t, err)
	assert.Equal(t, riskevaluate.DecisionApprove, result.Decision)
	assert.NotEmpty(t, result.DecisionId)

	decision, reasons := tdb.decisionFor(candidateId)
	assert.Equal(t, riskevaluate.DecisionApprove, decision)
	assert.Empty(t, reasons)
	assert.Equal(t, 1, tdb.countFor("portfolio_snapshots", candidateId))
	assert.Equal(t, 1, tdb.countFor("risk_contexts", candidateId))
	assert.Equal(t, 0, testutil.CountRows(t, tdb.db, "paper_orders"), "risk/evaluate never creates orders")
}

func TestHandle_Reject_DecisionIsStillJournalled(t *testing.T) {
	h, tdb := newHandler(t)
	// No USDT balance → INSUFFICIENT_BALANCE.
	candidateId := testutil.SeedCandidate(t, tdb.db, testutil.CandidateSeed{Side: "BUY"})

	result, err := h.Handle(context.Background(), riskevaluate.Command{TradeId: candidateId})

	require.NoError(t, err)
	assert.Equal(t, riskevaluate.DecisionReject, result.Decision)

	decision, reasons := tdb.decisionFor(candidateId)
	assert.Equal(t, riskevaluate.DecisionReject, decision)
	assert.Contains(t, reasons, riskevaluate.ReasonInsufficientBalance)
	assert.Equal(t, 0, testutil.CountRows(t, tdb.db, "paper_orders"))
}

func TestHandle_UnknownCandidate_ReturnsError(t *testing.T) {
	h, tdb := newHandler(t)

	_, err := h.Handle(context.Background(), riskevaluate.Command{TradeId: "does-not-exist"})

	assert.Error(t, err)
	assert.Equal(t, 0, testutil.CountRows(t, tdb.db, "risk_decisions"))
}

// --- helpers ---

type riskevaluateHandler interface {
	Handle(context.Context, riskevaluate.Command) (riskevaluate.Result, error)
}

type testDB struct {
	t  *testing.T
	db *sql.DB
}

func (d *testDB) decisionFor(candidateId string) (string, []string) {
	d.t.Helper()
	var decision string
	var reasons pq.StringArray
	err := d.db.QueryRow(`SELECT decision, reasons FROM risk_decisions WHERE candidate_id = $1`, candidateId).
		Scan(&decision, &reasons)
	require.NoError(d.t, err)
	return decision, reasons
}

// countFor counts rows in a candidate-keyed journal table. table must be a trusted identifier.
func (d *testDB) countFor(table, candidateId string) int {
	d.t.Helper()
	var n int
	require.NoError(d.t, d.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE candidate_id = $1`, candidateId).Scan(&n))
	return n
}
