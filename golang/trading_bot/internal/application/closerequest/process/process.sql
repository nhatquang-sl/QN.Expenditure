-- name: GetPendingCloseRequests :many
SELECT id, user_id, paper_order_id
FROM close_requests
WHERE status = 'PENDING'
ORDER BY created_at, id;

-- name: FailCloseRequest :exec
UPDATE close_requests
SET status       = 'FAILED',
    error        = $2,
    processed_at = $3
WHERE id = $1
  AND status = 'PENDING';
