ALTER TABLE orders
ADD COLUMN payment_channel_id VARCHAR(36);

CREATE INDEX idx_orders_payment_channel_created_status
ON orders(payment_channel_id, created_at, status);

CREATE TABLE IF NOT EXISTS payment_channel_reconciliation_cases (
    case_id VARCHAR(36) PRIMARY KEY,
    order_id VARCHAR(36) NOT NULL,
    order_no VARCHAR(32) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    payment_method VARCHAR(20) NOT NULL DEFAULT '',
    reason VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    resolved_channel_id VARCHAR(36),
    resolved_by VARCHAR(36),
    resolved_at DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_channel_reconciliation_order
ON payment_channel_reconciliation_cases(order_id);
CREATE INDEX IF NOT EXISTS idx_payment_channel_reconciliation_status
ON payment_channel_reconciliation_cases(status, created_at);

UPDATE orders
SET payment_channel_id = (
    SELECT channel.id
    FROM apps AS app
    JOIN payment_channels AS channel ON channel.user_id = app.user_id
    WHERE app.app_id = orders.app_id
      AND channel.code = orders.payment_method
      AND channel.created_at <= COALESCE(orders.paid_at, orders.created_at)
      AND (channel.deleted_at IS NULL OR channel.deleted_at > COALESCE(orders.paid_at, orders.created_at))
      AND (
          SELECT COUNT(*)
          FROM payment_channels AS candidate
          WHERE candidate.user_id = app.user_id
            AND candidate.code = orders.payment_method
            AND candidate.created_at <= COALESCE(orders.paid_at, orders.created_at)
            AND (candidate.deleted_at IS NULL OR candidate.deleted_at > COALESCE(orders.paid_at, orders.created_at))
      ) = 1
)
WHERE payment_channel_id IS NULL;

INSERT OR IGNORE INTO payment_channel_reconciliation_cases (
    case_id, order_id, order_no, app_id, payment_method, reason, status, created_at, updated_at
)
SELECT o.order_id, o.order_id, o.order_no, o.app_id, COALESCE(o.payment_method, ''),
       'historical payment channel ownership is missing or ambiguous', 'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM orders AS o
WHERE o.payment_channel_id IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM payment_channel_reconciliation_cases AS c WHERE c.order_id = o.order_id
  );
