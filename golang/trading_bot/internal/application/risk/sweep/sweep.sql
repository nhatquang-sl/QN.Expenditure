-- name: GetCandidatesWithoutDecision :many
-- (candidate, user) pairs still to evaluate: fresh candidates on a market the user
-- subscribed to before the signal, with trading enabled, risk limits set and no
-- decision yet.
SELECT ct.id AS candidate_id, s.user_id
FROM candidate_trades ct
JOIN symbol_subscriptions s ON s.symbol = ct.symbol
                           AND s.timeframe = ct.timeframe
                           AND s.created_at <= ct.created_at
JOIN trading_accounts ta ON ta.user_id = s.user_id
JOIN risk_limits rl ON rl.user_id = s.user_id
LEFT JOIN risk_decisions rd ON rd.candidate_id = ct.id AND rd.user_id = s.user_id
WHERE rd.id IS NULL
  AND ta.trading_enabled
  AND ct.created_at >= $1
ORDER BY ct.created_at, ct.id, s.user_id;
