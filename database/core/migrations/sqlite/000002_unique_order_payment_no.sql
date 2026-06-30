CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_payment_no_unique
ON orders(payment_no)
WHERE payment_no IS NOT NULL AND payment_no != '';
