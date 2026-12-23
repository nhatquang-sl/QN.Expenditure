package risksweep_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	riskevaluate "trading_bot/internal/application/risk/evaluate"
	risksweep "trading_bot/internal/application/risk/sweep"
	"trading_bot/internal/database/generated"
	"trading_bot/tests/testutil"
)

func TestHandle_EvaluatesOnlyFreshCandidatesWithoutDecision(t *testing.T) {
	db := testutil.Postgres(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now().UTC()

	fresh := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Symbol: "BTCUSDT", CreatedAt: now.Add(-5 * time.Minute)})
	stale := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Symbol: "ETHUSDT", CreatedAt: now.Add(-time.Hour)})
	decided := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Symbol: "SOLUSDT", CreatedAt: now.Add(-5 * time.Minute)})
	testutil.SeedDecision(t, db, decided, "REJECT", 0)

	evaluate := riskevaluate.NewHandler(db, riskevaluate.NewHardRiskGate(), riskevaluate.DefaultLimits(), 10_000, logger)
	h := risksweep.NewHandler(generated.New(db), evaluate, 15*time.Minute, logger)

	result, err := h.Handle(context.Background(), risksweep.Command{})

	require.NoError(t, err)
	assert.Equal(t, 1, result.Evaluated)
	hasDecision := func(candidateId string) bool {
		var n int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM risk_decisions WHERE candidate_id = $1`, candidateId).Scan(&n))
		return n == 1
	}
	assert.True(t, hasDecision(fresh), "fresh candidate is retried")
	assert.False(t, hasDecision(stale), "stale signal is left unevaluated")
	assert.True(t, hasDecision(decided), "existing decision untouched")
	assert.Equal(t, 2, testutil.CountRows(t, db, "risk_contexts"), "the seeded decision's context + the retried one")
}
