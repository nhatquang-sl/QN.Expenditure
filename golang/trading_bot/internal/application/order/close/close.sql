-- name: GetFilledPaperOrder :one
SELECT id, candidate_id, risk_decision_id, symbol, side, quantity, fill_price, status, created_at, updated_at
FROM paper_orders
WHERE id = $1 AND status = 'FILLED';

-- name: GetPaperFillByOrderId :one
SELECT id, candidate_id, paper_order_id, quantity, price, executed_at
FROM paper_fills
WHERE paper_order_id = $1;

-- name: InsertTradeOutcome :exec
INSERT INTO trade_outcomes (id, candidate_id, paper_fill_id, entry_price, exit_price, quantity, gross_pnl, net_pnl, closed_at, close_reason, exit_paper_order_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (candidate_id) DO NOTHING;

-- name: ClaimFilledOrder :execrows
-- Moves a BUY order FILLED → CLOSED. Zero rows affected means it is not closable.
UPDATE paper_orders
SET status     = 'CLOSED',
    updated_at = $2
WHERE id = $1
  AND status = 'FILLED';

-- name: ClosePositionByOrderId :exec
-- Closes the single lot opened by the given BUY order.
UPDATE positions
SET closed_at  = @closed_at::TIMESTAMPTZ,
    updated_at = @closed_at::TIMESTAMPTZ
WHERE paper_order_id = $1
  AND closed_at IS NULL;
