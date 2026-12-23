-- name: GetCandidatesWithoutDecision :many
-- Candidates whose evaluation failed or never ran, still fresh enough to act on.
SELECT ct.id
FROM candidate_trades ct
LEFT JOIN risk_decisions rd ON rd.candidate_id = ct.id
WHERE rd.id IS NULL
  AND ct.created_at >= $1
ORDER BY ct.created_at, ct.id;
