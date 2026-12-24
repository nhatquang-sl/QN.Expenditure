-- Multi-user: candidate trades stay shared market data; everything from the risk
-- decision onwards belongs to one user. Existing account rows have no owner, so
-- they are cleared rather than backfilled. Candidate trades are kept.
TRUNCATE portfolio_snapshots, risk_contexts, risk_decisions, paper_orders, paper_fills,
         positions, trade_outcomes, account_balances;

-- Settings, written by trading_api and read by the bot. user_id is the .NET
-- identity user Id; the user store is another database, so there is no FK to it.
CREATE TABLE trading_accounts (
    user_id            TEXT             NOT NULL PRIMARY KEY,
    starting_cash_usdt DOUBLE PRECISION NOT NULL,
    trading_enabled    BOOLEAN          NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ      NOT NULL,
    updated_at         TIMESTAMPTZ      NOT NULL
);

CREATE TABLE risk_limits (
    user_id                     TEXT             NOT NULL PRIMARY KEY REFERENCES trading_accounts (user_id),
    max_daily_loss_usdt         DOUBLE PRECISION NOT NULL,
    max_portfolio_exposure_usdt DOUBLE PRECISION NOT NULL,
    max_symbol_exposure_usdt    DOUBLE PRECISION NOT NULL,
    max_open_positions          INTEGER          NOT NULL,
    max_consecutive_losses      INTEGER          NOT NULL,
    min_order_size_usdt         DOUBLE PRECISION NOT NULL,
    order_size_usdt             DOUBLE PRECISION NOT NULL,
    updated_at                  TIMESTAMPTZ      NOT NULL,
    CHECK (order_size_usdt >= min_order_size_usdt)
);

CREATE TABLE symbol_subscriptions (
    user_id    TEXT        NOT NULL REFERENCES trading_accounts (user_id),
    symbol     TEXT        NOT NULL,
    timeframe  TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, symbol, timeframe)
);
CREATE INDEX symbol_subscriptions_market_idx ON symbol_subscriptions (symbol, timeframe);

-- KuCoin credentials, encrypted by trading_api; only the bot decrypts them.
CREATE TABLE exchange_credentials (
    user_id        TEXT        NOT NULL PRIMARY KEY REFERENCES trading_accounts (user_id),
    api_key_enc    BYTEA       NOT NULL,
    api_secret_enc BYTEA       NOT NULL,
    passphrase_enc BYTEA       NOT NULL,
    key_version    INTEGER     NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL,
    last_used_at   TIMESTAMPTZ NULL,
    last_error     TEXT        NULL
);

-- Real exchange balances, journalled per user with credentials.
ALTER TABLE account_balances ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);
ALTER TABLE account_balances DROP CONSTRAINT account_balances_asset_key;
ALTER TABLE account_balances ADD CONSTRAINT account_balances_user_asset_key UNIQUE (user_id, asset);

-- Account tables: one row per user and candidate.
ALTER TABLE portfolio_snapshots ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);
ALTER TABLE portfolio_snapshots DROP CONSTRAINT portfolio_snapshots_candidate_id_key;
ALTER TABLE portfolio_snapshots ADD CONSTRAINT portfolio_snapshots_user_candidate_key UNIQUE (user_id, candidate_id);

ALTER TABLE risk_contexts ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);
ALTER TABLE risk_contexts DROP CONSTRAINT risk_contexts_candidate_id_key;
ALTER TABLE risk_contexts ADD CONSTRAINT risk_contexts_user_candidate_key UNIQUE (user_id, candidate_id);

ALTER TABLE risk_decisions ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);
ALTER TABLE risk_decisions DROP CONSTRAINT risk_decisions_candidate_id_key;
ALTER TABLE risk_decisions ADD CONSTRAINT risk_decisions_user_candidate_key UNIQUE (user_id, candidate_id);
CREATE INDEX risk_decisions_user_created_idx ON risk_decisions (user_id, created_at DESC);

ALTER TABLE paper_orders ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);
ALTER TABLE paper_orders DROP CONSTRAINT paper_orders_candidate_id_key;
ALTER TABLE paper_orders ADD CONSTRAINT paper_orders_user_candidate_key UNIQUE (user_id, candidate_id);
CREATE INDEX paper_orders_user_status_idx ON paper_orders (user_id, status);

ALTER TABLE paper_fills ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);

ALTER TABLE positions ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);
DROP INDEX positions_open_symbol_idx;
CREATE INDEX positions_open_user_symbol_idx ON positions (user_id, symbol) WHERE closed_at IS NULL;

ALTER TABLE trade_outcomes ADD COLUMN user_id TEXT NOT NULL REFERENCES trading_accounts (user_id);
ALTER TABLE trade_outcomes DROP CONSTRAINT trade_outcomes_candidate_id_key;
ALTER TABLE trade_outcomes ADD CONSTRAINT trade_outcomes_user_candidate_key UNIQUE (user_id, candidate_id);
CREATE INDEX trade_outcomes_user_closed_idx ON trade_outcomes (user_id, closed_at DESC);

-- Close requests: trading_api inserts, the bot processes them on its tick.
CREATE TABLE close_requests (
    id             TEXT             NOT NULL PRIMARY KEY,
    user_id        TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    paper_order_id TEXT             NOT NULL REFERENCES paper_orders (id),
    status         TEXT             NOT NULL,
    net_pnl        DOUBLE PRECISION NULL,
    error          TEXT             NULL,
    created_at     TIMESTAMPTZ      NOT NULL,
    processed_at   TIMESTAMPTZ      NULL
);
-- At most one pending request per order, so repeated clicks are harmless.
CREATE UNIQUE INDEX close_requests_pending_idx ON close_requests (paper_order_id) WHERE status = 'PENDING';
