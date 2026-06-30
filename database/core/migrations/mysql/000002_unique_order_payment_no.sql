ALTER TABLE orders
ADD COLUMN payment_no_unique VARCHAR(64)
GENERATED ALWAYS AS (NULLIF(payment_no, '')) STORED;

CREATE UNIQUE INDEX idx_orders_payment_no_unique
ON orders(payment_no_unique);
