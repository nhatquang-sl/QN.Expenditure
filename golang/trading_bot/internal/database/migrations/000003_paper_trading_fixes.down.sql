UPDATE paper_orders SET status = 'FILLED' WHERE status = 'CLOSED';

ALTER TABLE trade_outcomes DROP COLUMN exit_paper_order_id;
ALTER TABLE trade_outcomes DROP COLUMN close_reason;

-- The old model keeps one row per symbol: keep the newest lot, and represent a
-- closed lot as quantity 0.
DELETE FROM positions p
USING positions q
WHERE p.symbol = q.symbol
  AND (p.updated_at, p.id) < (q.updated_at, q.id);

UPDATE positions SET quantity = 0 WHERE closed_at IS NOT NULL;

DROP INDEX IF EXISTS positions_open_symbol_idx;
ALTER TABLE positions DROP CONSTRAINT positions_paper_order_id_key;
ALTER TABLE positions ADD CONSTRAINT positions_symbol_key UNIQUE (symbol);
ALTER TABLE positions DROP COLUMN closed_at;
ALTER TABLE positions DROP COLUMN paper_order_id;
