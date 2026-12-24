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

const (
	userB = "user-b"
	userC = "user-c"
	userD = "user-d"
	userE = "user-e"
)

func TestHandle_EvaluatesFreshCandidatesForEachSubscribedUserWithoutDecision(t *testing.T) {
	db := testutil.Postgres(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now().UTC()
	early := now.Add(-time.Hour)

	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: testutil.DefaultUserId})
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: userB})
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: userC})
	testutil.SeedSubscription(t, db, testutil.DefaultUserId, "BTCUSDT", "1hour", early)
	testutil.SeedSubscription(t, db, testutil.DefaultUserId, "SOLUSDT", "1hour", early)
	testutil.SeedSubscription(t, db, userB, "ETHUSDT", "1hour", early)
	testutil.SeedSubscription(t, db, userC, "BTCUSDT", "1hour", now) // subscribed after the signal
	// User D has an account but no risk limits yet: nothing to evaluate against.
	_, err := db.Exec(`INSERT INTO trading_accounts (user_id, starting_cash_usdt, created_at, updated_at) VALUES ($1, 10000, $2, $2)`, userD, early)
	require.NoError(t, err)
	testutil.SeedSubscription(t, db, userD, "BTCUSDT", "1hour", early)
	testutil.SeedAccount(t, db, testutil.AccountSeed{UserId: userE, TradingDisabled: true})
	testutil.SeedSubscription(t, db, userE, "BTCUSDT", "1hour", early)

	fresh := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Symbol: "BTCUSDT", CreatedAt: now.Add(-5 * time.Minute)})
	stale := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Symbol: "BTCUSDT", CreatedAt: now.Add(-30 * time.Minute)})
	decided := testutil.SeedCandidate(t, db, testutil.CandidateSeed{Symbol: "SOLUSDT", CreatedAt: now.Add(-5 * time.Minute)})
	testutil.SeedDecision(t, db, decided, "REJECT", 0)

	evaluate := riskevaluate.NewHandler(db, riskevaluate.NewHardRiskGate(), 15*time.Minute, logger)
	h := risksweep.NewHandler(generated.New(db), evaluate, 15*time.Minute, logger)

	result, err := h.Handle(context.Background(), risksweep.Command{})

	require.NoError(t, err)
	assert.Equal(t, risksweep.Result{Evaluated: 1}, result, "nothing failed: users without limits are not attempted")
	hasDecision := func(candidateId, userId string) bool {
		var n int
		require.NoError(t, db.QueryRow(
			`SELECT COUNT(*) FROM risk_decisions WHERE candidate_id = $1 AND user_id = $2`, candidateId, userId).Scan(&n))
		return n == 1
	}
	assert.True(t, hasDecision(fresh, testutil.DefaultUserId), "fresh candidate is retried for its subscriber")
	assert.False(t, hasDecision(fresh, userB), "user B does not subscribe to BTCUSDT")
	assert.False(t, hasDecision(fresh, userC), "user C subscribed after the signal")
	assert.False(t, hasDecision(fresh, userD), "user D has no risk limits")
	assert.False(t, hasDecision(fresh, userE), "user E has trading disabled")
	assert.False(t, hasDecision(stale, testutil.DefaultUserId), "stale signal is left unevaluated")
	assert.True(t, hasDecision(decided, testutil.DefaultUserId), "existing decision untouched")
	assert.Equal(t, 2, testutil.CountRows(t, db, "risk_contexts"), "the seeded decision's context + the retried one")
}
