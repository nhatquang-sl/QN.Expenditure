-- name: GetTradingAccount :one
SELECT user_id, starting_cash_usdt, trading_enabled
FROM trading_accounts
WHERE user_id = $1;
