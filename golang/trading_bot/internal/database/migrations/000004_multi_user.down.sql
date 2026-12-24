-- Rows owned by different users cannot fit the single-user constraints, so the
-- account rows are cleared before they are restored. Candidate trades are kept.
DROP TABLE close_requests;
TRUNCATE portfolio_snapshots, risk_contexts, risk_decisions, paper_orders, paper_fills,
         positions, trade_outcomes, account_balances;

ALTER TABLE account_balances DROP CONSTRAINT account_balances_user_asset_key;
ALTER TABLE account_balances ADD CONSTRAINT account_balances_asset_key UNIQUE (asset);
ALTER TABLE account_balances DROP COLUMN user_id;
DROP TABLE exchange_credentials;

DROP INDEX trade_outcomes_user_closed_idx;
ALTER TABLE trade_outcomes DROP CONSTRAINT trade_outcomes_user_candidate_key;
ALTER TABLE trade_outcomes ADD CONSTRAINT trade_outcomes_candidate_id_key UNIQUE (candidate_id);
ALTER TABLE trade_outcomes DROP COLUMN user_id;

DROP INDEX positions_open_user_symbol_idx;
CREATE INDEX positions_open_symbol_idx ON positions (symbol) WHERE closed_at IS NULL;
ALTER TABLE positions DROP COLUMN user_id;

ALTER TABLE paper_fills DROP COLUMN user_id;

DROP INDEX paper_orders_user_status_idx;
ALTER TABLE paper_orders DROP CONSTRAINT paper_orders_user_candidate_key;
ALTER TABLE paper_orders ADD CONSTRAINT paper_orders_candidate_id_key UNIQUE (candidate_id);
ALTER TABLE paper_orders DROP COLUMN user_id;

DROP INDEX risk_decisions_user_created_idx;
ALTER TABLE risk_decisions DROP CONSTRAINT risk_decisions_user_candidate_key;
ALTER TABLE risk_decisions ADD CONSTRAINT risk_decisions_candidate_id_key UNIQUE (candidate_id);
ALTER TABLE risk_decisions DROP COLUMN user_id;

ALTER TABLE risk_contexts DROP CONSTRAINT risk_contexts_user_candidate_key;
ALTER TABLE risk_contexts ADD CONSTRAINT risk_contexts_candidate_id_key UNIQUE (candidate_id);
ALTER TABLE risk_contexts DROP COLUMN user_id;

ALTER TABLE portfolio_snapshots DROP CONSTRAINT portfolio_snapshots_user_candidate_key;
ALTER TABLE portfolio_snapshots ADD CONSTRAINT portfolio_snapshots_candidate_id_key UNIQUE (candidate_id);
ALTER TABLE portfolio_snapshots DROP COLUMN user_id;

DROP TABLE symbol_subscriptions;
DROP TABLE risk_limits;
DROP TABLE trading_accounts;
