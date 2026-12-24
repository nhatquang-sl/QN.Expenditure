package database_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tradingbotdb "trading_bot/internal/database"
	"trading_bot/tests/testutil"
)

// Migration 000003 backfills data written under the old one-row-per-symbol
// model. This test steps down to version 2 (exercising the down migration),
// seeds old-shape rows, then migrates forward and checks the backfill.
func TestMigration000003_BackfillsLotsOrderStatusAndOutcomes(t *testing.T) {
	db := testutil.Postgres(t)
	require.NoError(t, tradingbotdb.MigrateTo(db, 2))
	t.Cleanup(func() { require.NoError(t, tradingbotdb.Migrate(db)) })

	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// Two filled BUY orders on different symbols, seeded in the v2 shape.
	// "closed" was closed under the old model (outcome, position quantity 0);
	// "open" still holds its position.
	seedV2Lot(t, db, "closed", "BTCUSDT", 2, 100, now, true)
	seedV2Lot(t, db, "open", "ETHUSDT", 3, 50, now, false)

	// Stop at version 3: 000004 clears the single-user journal.
	require.NoError(t, tradingbotdb.MigrateTo(db, 3))

	type lot struct {
		orderId  string
		quantity float64
		closedAt sql.NullTime
	}
	lotFor := func(symbol string) lot {
		var l lot
		require.NoError(t, db.QueryRow(
			`SELECT paper_order_id, quantity, closed_at FROM positions WHERE symbol = $1`, symbol).
			Scan(&l.orderId, &l.quantity, &l.closedAt))
		return l
	}

	closed := lotFor("BTCUSDT")
	assert.Equal(t, "order-closed", closed.orderId, "paper_order_id backfilled by candidate")
	assert.Equal(t, 2.0, closed.quantity, "quantity restored from the fill")
	assert.True(t, closed.closedAt.Valid, "quantity 0 meant closed")

	open := lotFor("ETHUSDT")
	assert.Equal(t, "order-open", open.orderId)
	assert.Equal(t, 3.0, open.quantity)
	assert.False(t, open.closedAt.Valid)

	assert.Equal(t, "CLOSED", orderStatus(t, db, "order-closed"), "an order with an outcome is CLOSED")
	assert.Equal(t, "FILLED", orderStatus(t, db, "order-open"))

	var reason string
	var exitOrderId sql.NullString
	require.NoError(t, db.QueryRow(`SELECT close_reason, exit_paper_order_id FROM trade_outcomes`).
		Scan(&reason, &exitOrderId))
	assert.Equal(t, "MANUAL", reason, "existing outcomes were manual closes")
	assert.False(t, exitOrderId.Valid)

	// UNIQUE (symbol) is gone: a second lot on BTCUSDT is now allowed.
	seedCandidate(t, db, "c-second", "BTCUSDT", now)
	seedDecisionAndOrder(t, db, "second", "c-second", "BTCUSDT", 1, 100, "FILLED", now)
	_, err := db.Exec(`
		INSERT INTO positions (id, candidate_id, paper_order_id, symbol, asset, quantity, avg_entry_price,
		                       current_price, unrealized_pnl, created_at, updated_at)
		VALUES ('pos-second', 'c-second', 'order-second', 'BTCUSDT', 'BTC', 1, 100, 100, 0, $1, $1)`, now)
	assert.NoError(t, err)
}

// Migration 000004 makes the journal multi-user. Existing account rows have no
// owner, so they are cleared; candidate trades are shared market data and stay.
func TestMigration000004_ClearsAccountRowsButKeepsCandidates(t *testing.T) {
	db := testutil.Postgres(t)
	require.NoError(t, tradingbotdb.MigrateTo(db, 3))
	t.Cleanup(func() { require.NoError(t, tradingbotdb.Migrate(db)) })

	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	seedCandidate(t, db, "c-kept", "BTCUSDT", now)
	seedDecisionAndOrder(t, db, "kept", "c-kept", "BTCUSDT", 1, 100, "OPEN", now)
	exec(t, db, `INSERT INTO account_balances (id, asset, total, available, locked, updated_at)
		VALUES ('bal-1', 'USDT', 10, 10, 0, $1)`, now)

	require.NoError(t, tradingbotdb.Migrate(db))

	assert.Equal(t, 1, testutil.CountRows(t, db, "candidate_trades"), "shared signals are kept")
	for _, table := range []string{"portfolio_snapshots", "risk_contexts", "risk_decisions", "paper_orders", "account_balances"} {
		assert.Equal(t, 0, testutil.CountRows(t, db, table), table)
	}
}

// --- v2-shape seed helpers (raw SQL: the generated queries target the latest schema) ---

func seedV2Lot(t *testing.T, db *sql.DB, name, symbol string, qty, price float64, at time.Time, closed bool) {
	t.Helper()
	candidateId := "c-" + name
	seedCandidate(t, db, candidateId, symbol, at)
	seedDecisionAndOrder(t, db, name, candidateId, symbol, qty, price, "FILLED", at)

	exec(t, db, `INSERT INTO paper_fills (id, candidate_id, paper_order_id, quantity, price, executed_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, "fill-"+name, candidateId, "order-"+name, qty, price, at)

	positionQty := qty
	if closed {
		positionQty = 0
		exec(t, db, `INSERT INTO trade_outcomes (id, candidate_id, paper_fill_id, entry_price, exit_price,
			quantity, gross_pnl, net_pnl, closed_at)
			VALUES ($1, $2, $3, $4, $4, $5, 0, 0, $6)`, "outcome-"+name, candidateId, "fill-"+name, price, qty, at)
	}
	exec(t, db, `INSERT INTO positions (id, candidate_id, symbol, asset, quantity, avg_entry_price,
		current_price, unrealized_pnl, created_at, updated_at)
		VALUES ($1, $2, $3, $3, $4, $5, $5, 0, $6, $6)`, "pos-"+name, candidateId, symbol, positionQty, price, at)
}

func seedCandidate(t *testing.T, db *sql.DB, id, symbol string, at time.Time) {
	t.Helper()
	exec(t, db, `INSERT INTO candidate_trades (id, symbol, timeframe, side, entry_price, strategy_name,
		strategy_version, rsi, bb_upper, bb_middle, bb_lower, bb_width, bb_percent_b, rsi_slope,
		divergence_type, score, reasons, idempotency_key, created_at)
		VALUES ($1, $2, '1hour', 'BUY', 100, 'RSI_DIVERGENCE', '1.0.0', 0, 0, 0, 0, 0, 0, 0, 0, 65, '{}', $1, $3)`,
		id, symbol, at)
}

func seedDecisionAndOrder(t *testing.T, db *sql.DB, name, candidateId, symbol string, qty, price float64, status string, at time.Time) {
	t.Helper()
	exec(t, db, `INSERT INTO portfolio_snapshots (id, candidate_id, equity, available_cash, total_exposure,
		unrealized_pnl, open_positions, captured_at) VALUES ($1, $2, 0, 0, 0, 0, 0, $3)`, "snap-"+name, candidateId, at)
	exec(t, db, `INSERT INTO risk_contexts (id, candidate_id, portfolio_snapshot_id, generated_at, raw_json)
		VALUES ($1, $2, $3, $4, '{}')`, "ctx-"+name, candidateId, "snap-"+name, at)
	exec(t, db, `INSERT INTO risk_decisions (id, candidate_id, risk_context_id, decision, position_size, reasons, created_at)
		VALUES ($1, $2, $3, 'APPROVE', $4, '{}', $5)`, "dec-"+name, candidateId, "ctx-"+name, qty*price, at)
	exec(t, db, `INSERT INTO paper_orders (id, candidate_id, risk_decision_id, symbol, side, quantity, fill_price,
		status, created_at, updated_at) VALUES ($1, $2, $3, $4, 'BUY', $5, $6, $7, $8, $8)`,
		"order-"+name, candidateId, "dec-"+name, symbol, qty, price, status, at)
}

func orderStatus(t *testing.T, db *sql.DB, id string) string {
	t.Helper()
	var s string
	require.NoError(t, db.QueryRow(`SELECT status FROM paper_orders WHERE id = $1`, id).Scan(&s))
	return s
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.Exec(query, args...)
	require.NoError(t, err)
}
