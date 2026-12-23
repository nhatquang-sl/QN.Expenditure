-- name: LockRiskEvaluation :exec
-- Serialises risk evaluations for the rest of the transaction, so each one sees
-- the approvals committed before it. Released on commit or rollback.
SELECT pg_advisory_xact_lock(hashtext('trading_bot:risk_evaluate'));

-- name: GetCandidateTrade :one
SELECT id, symbol, timeframe, side, entry_price,
       strategy_name, strategy_version,
       rsi, bb_upper, bb_middle, bb_lower, bb_width, bb_percent_b, rsi_slope,
       divergence_type, score, reasons, idempotency_key, created_at
FROM candidate_trades
WHERE id = $1;

-- name: GetOpenPositions :many
SELECT *
FROM positions
WHERE closed_at IS NULL
ORDER BY symbol;

-- name: InsertPortfolioSnapshot :exec
INSERT INTO portfolio_snapshots (id, candidate_id, equity, available_cash, total_exposure, unrealized_pnl, open_positions, captured_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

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
VALUES ($1, $2, $3, $4, $5);

-- name: InsertRiskDecision :exec
INSERT INTO risk_decisions (id, candidate_id, risk_context_id, decision, position_size, reasons, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetPendingBuyExposure :many
-- BUYs that have committed cash but not yet filled: OPEN BUY orders, and
-- APPROVED BUY decisions that order/create has not turned into an order yet.
-- Both reserve a position slot and cash.
SELECT symbol,
       COUNT(*)::INTEGER                         AS pending_count,
       COALESCE(SUM(notional), 0)::DOUBLE PRECISION AS notional
FROM (
    SELECT po.symbol, po.quantity * po.fill_price AS notional
    FROM paper_orders po
    WHERE po.status = 'OPEN'
      AND po.side = 'BUY'
    UNION ALL
    SELECT ct.symbol, rd.position_size AS notional
    FROM risk_decisions rd
    JOIN candidate_trades ct ON ct.id = rd.candidate_id
    LEFT JOIN paper_orders po ON po.candidate_id = rd.candidate_id
    WHERE rd.decision = 'APPROVE'
      AND ct.side = 'BUY'
      AND po.id IS NULL
) pending
GROUP BY symbol
ORDER BY symbol;

-- name: GetPaperCashLedger :one
-- Inputs to the virtual cash balance: start + realised - open lot cost - pending BUY notional.
SELECT
    (SELECT COALESCE(SUM(net_pnl), 0) FROM trade_outcomes)::DOUBLE PRECISION AS realised_pnl,
    (SELECT COALESCE(SUM(quantity * avg_entry_price), 0) FROM positions WHERE closed_at IS NULL)::DOUBLE PRECISION AS open_lot_cost,
    (
        (SELECT COALESCE(SUM(quantity * fill_price), 0) FROM paper_orders WHERE status = 'OPEN' AND side = 'BUY')
        + (SELECT COALESCE(SUM(rd.position_size), 0)
           FROM risk_decisions rd
           JOIN candidate_trades ct ON ct.id = rd.candidate_id
           LEFT JOIN paper_orders po ON po.candidate_id = rd.candidate_id
           WHERE rd.decision = 'APPROVE' AND ct.side = 'BUY' AND po.id IS NULL)
    )::DOUBLE PRECISION AS pending_buy_notional;

-- name: GetPendingSellSymbols :many
-- Symbols with a SELL in flight: an OPEN SELL order, or an APPROVED SELL
-- decision that order/create has not turned into an order yet.
SELECT po.symbol
FROM paper_orders po
WHERE po.status = 'OPEN'
  AND po.side = 'SELL'
UNION
SELECT ct.symbol
FROM risk_decisions rd
JOIN candidate_trades ct ON ct.id = rd.candidate_id
LEFT JOIN paper_orders po ON po.candidate_id = rd.candidate_id
WHERE rd.decision = 'APPROVE'
  AND ct.side = 'SELL'
  AND po.id IS NULL;

-- name: GetRiskDecisionByCandidate :one
SELECT id, candidate_id, risk_context_id, decision, position_size, reasons, created_at
FROM risk_decisions
WHERE candidate_id = $1;
