-- name: GetCandidateTrade :one
SELECT id, symbol, timeframe, side, entry_price,
       strategy_name, strategy_version,
       rsi, bb_upper, bb_middle, bb_lower, bb_width, bb_percent_b, rsi_slope,
       divergence_type, score, reasons, idempotency_key, created_at
FROM candidate_trades
WHERE id = $1;

-- name: GetAccountBalances :many
SELECT id, asset, total, available, locked, updated_at
FROM account_balances
ORDER BY asset;

-- name: GetOpenPositions :many
SELECT *
FROM positions
WHERE closed_at IS NULL
ORDER BY symbol;

-- name: InsertPortfolioSnapshot :exec
INSERT INTO portfolio_snapshots (id, candidate_id, equity, available_cash, total_exposure, unrealized_pnl, open_positions, captured_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (candidate_id) DO NOTHING;

-- name: GetDailyPnL :one
SELECT COALESCE(SUM(net_pnl), 0)::DOUBLE PRECISION AS daily_pnl
FROM trade_outcomes
WHERE closed_at >= $1;

-- name: GetRecentTradeOutcomes :many
SELECT *
FROM trade_outcomes
ORDER BY closed_at DESC
LIMIT $1;

-- name: InsertRiskContext :exec
INSERT INTO risk_contexts (id, candidate_id, portfolio_snapshot_id, generated_at, raw_json)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (candidate_id) DO NOTHING;

-- name: InsertRiskDecision :exec
INSERT INTO risk_decisions (id, candidate_id, risk_context_id, decision, position_size, reasons, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (candidate_id) DO NOTHING;

-- name: GetOpenBuyOrdersExposure :many
-- OPEN BUY orders reserve a position slot and cash before they fill.
SELECT symbol,
       COUNT(*)::INTEGER                                   AS order_count,
       COALESCE(SUM(quantity * fill_price), 0)::DOUBLE PRECISION AS notional
FROM paper_orders
WHERE status = 'OPEN'
  AND side = 'BUY'
GROUP BY symbol
ORDER BY symbol;

-- name: GetPaperCashLedger :one
-- Inputs to the virtual cash balance: start + realised - open lot cost - OPEN BUY notional.
SELECT
    (SELECT COALESCE(SUM(net_pnl), 0) FROM trade_outcomes)::DOUBLE PRECISION AS realised_pnl,
    (SELECT COALESCE(SUM(quantity * avg_entry_price), 0) FROM positions WHERE closed_at IS NULL)::DOUBLE PRECISION AS open_lot_cost,
    (SELECT COALESCE(SUM(quantity * fill_price), 0) FROM paper_orders WHERE status = 'OPEN' AND side = 'BUY')::DOUBLE PRECISION AS open_buy_notional;

-- name: GetOpenSellOrderBySymbol :one
SELECT id, candidate_id, symbol, quantity, fill_price, created_at
FROM paper_orders
WHERE symbol = $1
  AND side = 'SELL'
  AND status = 'OPEN'
ORDER BY created_at
LIMIT 1;

-- name: GetRiskDecisionByCandidate :one
SELECT id, candidate_id, risk_context_id, decision, position_size, reasons, created_at
FROM risk_decisions
WHERE candidate_id = $1;

-- name: GetCandidatesWithoutDecision :many
-- Candidates whose evaluation failed or never ran, still fresh enough to act on.
SELECT ct.id
FROM candidate_trades ct
LEFT JOIN risk_decisions rd ON rd.candidate_id = ct.id
WHERE rd.id IS NULL
  AND ct.created_at >= $1
ORDER BY ct.created_at, ct.id;
