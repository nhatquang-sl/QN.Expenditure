-- trading_api reads the trading tables through this role; the bot stays the
-- single writer of trading history. Production's login, trading_api_login, is
-- created outside migrations (it has a password) and granted this role, by
-- credentials/qex/trading-api-login.sql on every deploy.
-- Roles are cluster-wide, so creation is guarded.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'trading_api') THEN
        CREATE ROLE trading_api NOLOGIN;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO trading_api;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO trading_api;

-- Tables later migrations create are readable without a new grant. Writes are
-- granted table by table, in the migration that needs them.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO trading_api;
