-- name: GetSubscribedMarkets :many
-- Every symbol × timeframe at least one user with trading enabled subscribes to.
SELECT DISTINCT s.symbol, s.timeframe
FROM symbol_subscriptions s
JOIN trading_accounts ta ON ta.user_id = s.user_id
WHERE ta.trading_enabled
ORDER BY s.symbol, s.timeframe;
