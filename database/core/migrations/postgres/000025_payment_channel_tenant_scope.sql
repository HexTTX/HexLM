ALTER TABLE orders
ADD COLUMN payment_channel_id VARCHAR(36);

CREATE INDEX IF NOT EXISTS idx_orders_payment_channel_created_status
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
    resolved_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_channel_reconciliation_order
ON payment_channel_reconciliation_cases(order_id);
CREATE INDEX IF NOT EXISTS idx_payment_channel_reconciliation_status
ON payment_channel_reconciliation_cases(status, created_at);

UPDATE orders AS target
SET payment_channel_id = channel.id
FROM apps AS app
JOIN payment_channels AS channel ON channel.user_id = app.user_id
WHERE target.app_id = app.app_id
  AND target.payment_channel_id IS NULL
  AND channel.code = target.payment_method
  AND channel.created_at <= COALESCE(target.paid_at, target.created_at)
  AND (channel.deleted_at IS NULL OR channel.deleted_at > COALESCE(target.paid_at, target.created_at))
  AND (
      SELECT COUNT(*)
      FROM payment_channels AS candidate
      WHERE candidate.user_id = app.user_id
        AND candidate.code = target.payment_method
        AND candidate.created_at <= COALESCE(target.paid_at, target.created_at)
        AND (candidate.deleted_at IS NULL OR candidate.deleted_at > COALESCE(target.paid_at, target.created_at))
  ) = 1;

INSERT INTO payment_channel_reconciliation_cases (
    case_id, order_id, order_no, app_id, payment_method, reason, status, created_at, updated_at
)
SELECT o.order_id, o.order_id, o.order_no, o.app_id, COALESCE(o.payment_method, ''),
       'historical payment channel ownership is missing or ambiguous', 'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM orders AS o
WHERE o.payment_channel_id IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM payment_channel_reconciliation_cases AS c WHERE c.order_id = o.order_id
  );
