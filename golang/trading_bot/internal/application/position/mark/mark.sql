-- name: GetOpenLotSymbols :many
SELECT DISTINCT symbol
FROM positions
WHERE closed_at IS NULL
ORDER BY symbol;

-- name: UpdatePositionMark :exec
-- Marks every open lot on a symbol to the latest price.
UPDATE positions
SET current_price  = $2,
    unrealized_pnl = ($2 - avg_entry_price) * quantity,
    updated_at     = $3
WHERE symbol = $1
  AND closed_at IS NULL;
