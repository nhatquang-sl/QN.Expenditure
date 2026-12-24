-- Market layer: candidate trades are shared by every user.
CREATE TABLE candidate_trades (
    id               TEXT        NOT NULL PRIMARY KEY,
    symbol           TEXT        NOT NULL,
    timeframe        TEXT        NOT NULL,
    side             TEXT        NOT NULL,
    entry_price      DOUBLE PRECISION NOT NULL,
    strategy_name    TEXT        NOT NULL,
    strategy_version TEXT        NOT NULL,
    rsi              DOUBLE PRECISION NOT NULL,
    bb_upper         DOUBLE PRECISION NOT NULL,
    bb_middle        DOUBLE PRECISION NOT NULL,
    bb_lower         DOUBLE PRECISION NOT NULL,
    bb_width         DOUBLE PRECISION NOT NULL,
    bb_percent_b     DOUBLE PRECISION NOT NULL,
    rsi_slope        DOUBLE PRECISION NOT NULL,
    divergence_type  INTEGER     NOT NULL,
    score            INTEGER     NOT NULL,
    reasons          TEXT[]      NOT NULL,
    idempotency_key  TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    UNIQUE (idempotency_key)
);

-- Settings: written by trading_api, read by the bot. user_id is the .NET
-- identity user Id (another database, so no FK to the user store).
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
CREATE TABLE account_balances (
    id         TEXT             NOT NULL PRIMARY KEY,
    asset      TEXT             NOT NULL,
    total      DOUBLE PRECISION NOT NULL,
    available  DOUBLE PRECISION NOT NULL,
    locked     DOUBLE PRECISION NOT NULL,
    updated_at TIMESTAMPTZ      NOT NULL,
    user_id    TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (user_id, asset)
);

-- Account layer: every row belongs to one user.
CREATE TABLE portfolio_snapshots (
    id             TEXT             NOT NULL PRIMARY KEY,
    candidate_id   TEXT             NOT NULL REFERENCES candidate_trades (id),
    equity         DOUBLE PRECISION NOT NULL,
    available_cash DOUBLE PRECISION NOT NULL,
    total_exposure DOUBLE PRECISION NOT NULL,
    unrealized_pnl DOUBLE PRECISION NOT NULL,
    open_positions INTEGER          NOT NULL,
    captured_at    TIMESTAMPTZ      NOT NULL,
    user_id        TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (user_id, candidate_id)
);

CREATE TABLE paper_orders (
    id               TEXT             NOT NULL PRIMARY KEY,
    candidate_id     TEXT             NOT NULL REFERENCES candidate_trades (id),
    risk_decision_id TEXT             NOT NULL REFERENCES risk_decisions (id),
    symbol           TEXT             NOT NULL,
    side             TEXT             NOT NULL,
    quantity         DOUBLE PRECISION NOT NULL,
    fill_price       DOUBLE PRECISION NOT NULL,
    status           TEXT             NOT NULL,
    created_at       TIMESTAMPTZ      NOT NULL,
    updated_at       TIMESTAMPTZ      NOT NULL,
    user_id          TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (user_id, candidate_id)
);
CREATE INDEX paper_orders_user_status_idx ON paper_orders (user_id, status);

CREATE TABLE positions (
    id              TEXT             NOT NULL PRIMARY KEY,
    candidate_id    TEXT             NOT NULL REFERENCES candidate_trades (id),
    symbol          TEXT             NOT NULL,
    asset           TEXT             NOT NULL,
    quantity        DOUBLE PRECISION NOT NULL,
    avg_entry_price DOUBLE PRECISION NOT NULL,
    current_price   DOUBLE PRECISION NOT NULL,
    unrealized_pnl  DOUBLE PRECISION NOT NULL,
    created_at      TIMESTAMPTZ      NOT NULL,
    updated_at      TIMESTAMPTZ      NOT NULL,
    paper_order_id  TEXT             NOT NULL REFERENCES paper_orders (id),
    closed_at       TIMESTAMPTZ      NULL,
    user_id         TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (paper_order_id)
);
CREATE INDEX positions_open_user_symbol_idx ON positions (user_id, symbol) WHERE closed_at IS NULL;

CREATE TABLE risk_contexts (
    id                    TEXT        NOT NULL PRIMARY KEY,
    candidate_id          TEXT        NOT NULL REFERENCES candidate_trades (id),
    portfolio_snapshot_id TEXT        NOT NULL REFERENCES portfolio_snapshots (id),
    generated_at          TIMESTAMPTZ NOT NULL,
    raw_json              TEXT        NOT NULL,
    user_id               TEXT        NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (user_id, candidate_id)
);

CREATE TABLE risk_decisions (
    id              TEXT             NOT NULL PRIMARY KEY,
    candidate_id    TEXT             NOT NULL REFERENCES candidate_trades (id),
    risk_context_id TEXT             NOT NULL REFERENCES risk_contexts (id),
    decision        TEXT             NOT NULL,
    position_size   DOUBLE PRECISION NOT NULL,
    reasons         TEXT[]           NOT NULL,
    created_at      TIMESTAMPTZ      NOT NULL,
    user_id         TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (user_id, candidate_id)
);
CREATE INDEX risk_decisions_user_created_idx ON risk_decisions (user_id, created_at DESC);

CREATE TABLE paper_fills (
    id             TEXT             NOT NULL PRIMARY KEY,
    candidate_id   TEXT             NOT NULL REFERENCES candidate_trades (id),
    paper_order_id TEXT             NOT NULL REFERENCES paper_orders (id),
    quantity       DOUBLE PRECISION NOT NULL,
    price          DOUBLE PRECISION NOT NULL,
    executed_at    TIMESTAMPTZ      NOT NULL,
    user_id        TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (paper_order_id)
);

CREATE TABLE trade_outcomes (
    id                  TEXT             NOT NULL PRIMARY KEY,
    candidate_id        TEXT             NOT NULL REFERENCES candidate_trades (id),
    paper_fill_id       TEXT             NOT NULL REFERENCES paper_fills (id),
    entry_price         DOUBLE PRECISION NOT NULL,
    exit_price          DOUBLE PRECISION NOT NULL,
    quantity            DOUBLE PRECISION NOT NULL,
    gross_pnl           DOUBLE PRECISION NOT NULL,
    net_pnl             DOUBLE PRECISION NOT NULL,
    closed_at           TIMESTAMPTZ      NOT NULL,
    close_reason        TEXT             NOT NULL DEFAULT 'MANUAL',
    exit_paper_order_id TEXT             NULL REFERENCES paper_orders (id),
    user_id             TEXT             NOT NULL REFERENCES trading_accounts (user_id),
    UNIQUE (user_id, candidate_id)
);
CREATE INDEX trade_outcomes_user_closed_idx ON trade_outcomes (user_id, closed_at DESC);

-- Commands: trading_api inserts close requests, the bot processes them on its tick.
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
CREATE UNIQUE INDEX close_requests_pending_idx ON close_requests (paper_order_id) WHERE status = 'PENDING';
