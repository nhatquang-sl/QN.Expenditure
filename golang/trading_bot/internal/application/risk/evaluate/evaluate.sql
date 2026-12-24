-- name: LockRiskEvaluation :exec
-- Serialises one user's risk evaluations for the rest of the transaction, so
-- each sees the approvals committed before it. Keyed per user, so users never
-- wait on each other. Released on commit or rollback.
SELECT pg_advisory_xact_lock(hashtext('trading_bot:risk_evaluate:' || @user_id::TEXT));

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
WHERE user_id = $1
  AND closed_at IS NULL
ORDER BY symbol;

-- name: InsertPortfolioSnapshot :exec
INSERT INTO portfolio_snapshots (id, user_id, candidate_id, equity, available_cash, total_exposure, unrealized_pnl, open_positions, captured_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: GetDailyPnL :one
SELECT COALESCE(SUM(net_pnl), 0)::DOUBLE PRECISION AS daily_pnl
FROM trade_outcomes
WHERE user_id = $1
  AND closed_at >= $2;

-- name: GetRecentTradeOutcomes :many
SELECT *
FROM trade_outcomes
WHERE user_id = $1
ORDER BY closed_at DESC
LIMIT $2;

-- name: InsertRiskContext :exec
INSERT INTO risk_contexts (id, user_id, candidate_id, portfolio_snapshot_id, generated_at, raw_json)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertRiskDecision :exec
INSERT INTO risk_decisions (id, user_id, candidate_id, risk_context_id, decision, position_size, reasons, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: GetPendingBuyExposure :many
-- BUYs that have committed cash but not yet filled: OPEN BUY orders, and
-- APPROVED BUY decisions that order/create has not turned into an order yet
-- and still can (candidate created at or after @fresh_since). Both reserve a
-- position slot and cash.
SELECT symbol,
       COUNT(*)::INTEGER                         AS pending_count,
       COALESCE(SUM(notional), 0)::DOUBLE PRECISION AS notional
FROM (
    SELECT po.symbol, po.quantity * po.fill_price AS notional
    FROM paper_orders po
    WHERE po.user_id = @user_id
      AND po.status = 'OPEN'
      AND po.side = 'BUY'
    UNION ALL
    SELECT ct.symbol, rd.position_size AS notional
    FROM risk_decisions rd
    JOIN candidate_trades ct ON ct.id = rd.candidate_id
    LEFT JOIN paper_orders po ON po.candidate_id = rd.candidate_id AND po.user_id = rd.user_id
    WHERE rd.user_id = @user_id
      AND rd.decision = 'APPROVE'
      AND ct.side = 'BUY'
      AND ct.created_at >= @fresh_since
      AND po.id IS NULL
) pending
GROUP BY symbol
ORDER BY symbol;

-- name: GetPaperCashLedger :one
-- Inputs to the virtual cash balance: start + realised - open lot cost - pending
-- BUY notional (an unordered approval counts only while it can still be ordered).
SELECT
    (SELECT COALESCE(SUM(t.net_pnl), 0) FROM trade_outcomes t WHERE t.user_id = @user_id)::DOUBLE PRECISION AS realised_pnl,
    (SELECT COALESCE(SUM(p.quantity * p.avg_entry_price), 0) FROM positions p
     WHERE p.user_id = @user_id AND p.closed_at IS NULL)::DOUBLE PRECISION AS open_lot_cost,
    (
        (SELECT COALESCE(SUM(o.quantity * o.fill_price), 0) FROM paper_orders o
         WHERE o.user_id = @user_id AND o.status = 'OPEN' AND o.side = 'BUY')
        + (SELECT COALESCE(SUM(rd.position_size), 0)
           FROM risk_decisions rd
           JOIN candidate_trades ct ON ct.id = rd.candidate_id
           LEFT JOIN paper_orders po ON po.candidate_id = rd.candidate_id AND po.user_id = rd.user_id
           WHERE rd.user_id = @user_id AND rd.decision = 'APPROVE' AND ct.side = 'BUY'
             AND ct.created_at >= @fresh_since AND po.id IS NULL)
    )::DOUBLE PRECISION AS pending_buy_notional;

-- name: GetPendingSellSymbols :many
-- Symbols with a SELL in flight: an OPEN SELL order, or an APPROVED SELL
-- decision that order/create has not turned into an order yet and still can.
SELECT po.symbol
FROM paper_orders po
WHERE po.user_id = @user_id
  AND po.status = 'OPEN'
  AND po.side = 'SELL'
UNION
SELECT ct.symbol
FROM risk_decisions rd
JOIN candidate_trades ct ON ct.id = rd.candidate_id
LEFT JOIN paper_orders po ON po.candidate_id = rd.candidate_id AND po.user_id = rd.user_id
WHERE rd.user_id = @user_id
  AND rd.decision = 'APPROVE'
  AND ct.side = 'SELL'
  AND ct.created_at >= @fresh_since
  AND po.id IS NULL;

-- name: GetRiskDecisionByCandidate :one
SELECT id, candidate_id, risk_context_id, decision, position_size, reasons, created_at
FROM risk_decisions
WHERE candidate_id = $1
  AND user_id = $2;

-- name: GetTradingAccount :one
-- The user's paper starting cash and risk limits.
SELECT ta.starting_cash_usdt,
       rl.max_daily_loss_usdt, rl.max_portfolio_exposure_usdt, rl.max_symbol_exposure_usdt,
       rl.max_open_positions, rl.max_consecutive_losses, rl.min_order_size_usdt, rl.order_size_usdt
FROM trading_accounts ta
JOIN risk_limits rl ON rl.user_id = ta.user_id
WHERE ta.user_id = $1;
