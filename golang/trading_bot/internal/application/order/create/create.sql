-- name: GetApprovedDecisionsWithoutOrder :many
-- Approved decisions not yet ordered, for users with trading enabled, on
-- candidates created at or after the cutoff. An older approval has expired: its
-- signal is stale.
SELECT rd.id, rd.user_id, rd.candidate_id, rd.risk_context_id, rd.position_size,
       ct.symbol, ct.side, ct.entry_price
FROM risk_decisions rd
JOIN candidate_trades ct ON ct.id = rd.candidate_id
JOIN trading_accounts ta ON ta.user_id = rd.user_id
LEFT JOIN paper_orders po ON po.candidate_id = rd.candidate_id AND po.user_id = rd.user_id
WHERE rd.decision = 'APPROVE'
  AND ta.trading_enabled
  AND ct.created_at >= $1
  AND po.id IS NULL;

-- name: InsertPaperOrder :exec
INSERT INTO paper_orders (id, user_id, candidate_id, risk_decision_id, symbol, side, quantity, fill_price, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (user_id, candidate_id) DO NOTHING;
