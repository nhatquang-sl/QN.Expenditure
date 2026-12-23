-- name: GetOpenPaperOrders :many
SELECT id, candidate_id, risk_decision_id, symbol, side, quantity, fill_price, created_at, updated_at
FROM paper_orders
WHERE status = 'OPEN'
ORDER BY created_at ASC;

-- name: UpdatePaperOrderStatus :exec
UPDATE paper_orders
SET status     = $2,
    updated_at = $3
WHERE id = $1;

-- name: InsertPaperFill :exec
INSERT INTO paper_fills (id, candidate_id, paper_order_id, quantity, price, executed_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (paper_order_id) DO NOTHING;

-- name: ClaimOpenOrder :execrows
-- Moves an order OPEN → FILLED. Zero rows affected means another run already claimed it.
UPDATE paper_orders
SET status     = 'FILLED',
    updated_at = $2
WHERE id = $1
  AND status = 'OPEN';

-- name: InsertPosition :exec
-- One lot per filled BUY order; a re-run for the same order is a no-op.
INSERT INTO positions (id, candidate_id, paper_order_id, symbol, asset, quantity, avg_entry_price, current_price, unrealized_pnl, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (paper_order_id) DO NOTHING;

-- name: GetOpenLotsBySymbol :many
SELECT p.id, p.candidate_id, p.paper_order_id, p.symbol, p.quantity, p.avg_entry_price,
       pf.id AS paper_fill_id
FROM positions p
JOIN paper_fills pf ON pf.paper_order_id = p.paper_order_id
WHERE p.symbol = $1
  AND p.closed_at IS NULL
ORDER BY p.created_at, p.id;
