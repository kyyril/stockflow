CREATE TABLE idempotency_keys (
    key TEXT PRIMARY KEY,
    order_id INTEGER NOT NULL REFERENCES sales_orders(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
