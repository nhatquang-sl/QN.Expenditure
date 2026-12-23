-- Week 3–4 fixes: one position row per filled BUY order (a "lot"), a terminal
-- CLOSED order status, and outcome provenance.

-- positions: one lot per filled order instead of one row per symbol.
ALTER TABLE positions ADD COLUMN paper_order_id TEXT REFERENCES paper_orders (id);
ALTER TABLE positions ADD COLUMN closed_at TIMESTAMPTZ NULL;

-- paper_orders is UNIQUE (candidate_id), so the candidate identifies the order.
UPDATE positions p
SET paper_order_id = po.id
FROM paper_orders po
WHERE po.candidate_id = p.candidate_id;

-- Under the old model a closed position had quantity 0. Restore the lot's
-- quantity from its fill and mark it closed instead.
UPDATE positions p
SET closed_at = p.updated_at,
    quantity  = pf.quantity
FROM paper_fills pf
WHERE pf.paper_order_id = p.paper_order_id
  AND p.quantity = 0;

ALTER TABLE positions ALTER COLUMN paper_order_id SET NOT NULL;
ALTER TABLE positions ADD CONSTRAINT positions_paper_order_id_key UNIQUE (paper_order_id);
ALTER TABLE positions DROP CONSTRAINT positions_symbol_key;
CREATE INDEX positions_open_symbol_idx ON positions (symbol) WHERE closed_at IS NULL;

-- trade_outcomes: why the lot was closed, and which SELL order closed it.
ALTER TABLE trade_outcomes ADD COLUMN close_reason TEXT NOT NULL DEFAULT 'MANUAL';
ALTER TABLE trade_outcomes ADD COLUMN exit_paper_order_id TEXT NULL REFERENCES paper_orders (id);

-- paper_orders: an order with an outcome is CLOSED, so it can never be closed again.
UPDATE paper_orders po
SET status = 'CLOSED'
FROM paper_fills pf
JOIN trade_outcomes t ON t.paper_fill_id = pf.id
WHERE pf.paper_order_id = po.id
  AND po.status = 'FILLED';
