-- name: InsertTradingAccountIfMissing :execrows
INSERT INTO trading_accounts (user_id, starting_cash_usdt, trading_enabled, created_at, updated_at)
VALUES ($1, $2, TRUE, $3, $3)
ON CONFLICT (user_id) DO NOTHING;

-- name: InsertRiskLimits :exec
INSERT INTO risk_limits (user_id, max_daily_loss_usdt, max_portfolio_exposure_usdt, max_symbol_exposure_usdt,
                         max_open_positions, max_consecutive_losses, min_order_size_usdt, order_size_usdt, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: InsertSymbolSubscription :exec
INSERT INTO symbol_subscriptions (user_id, symbol, timeframe, created_at)
VALUES ($1, $2, $3, $4);

-- name: InsertExchangeCredentials :exec
INSERT INTO exchange_credentials (user_id, api_key_enc, api_secret_enc, passphrase_enc, key_version, created_at)
VALUES ($1, $2, $3, $4, $5, $6);
