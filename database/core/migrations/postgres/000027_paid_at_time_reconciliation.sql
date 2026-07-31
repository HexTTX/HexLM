ALTER TABLE orders
ADD COLUMN paid_at_unix_ms BIGINT;

CREATE TABLE IF NOT EXISTS order_paid_time_reconciliation_cases (
    case_id VARCHAR(36) PRIMARY KEY,
    order_id VARCHAR(36) NOT NULL,
    order_no VARCHAR(32) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    original_paid_at TEXT NOT NULL,
    reason VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    resolution_reason VARCHAR(500) NOT NULL DEFAULT '',
    resolved_by VARCHAR(36) NOT NULL DEFAULT '',
    resolved_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_order_paid_time_reconciliation_order
ON order_paid_time_reconciliation_cases(order_id);

CREATE INDEX IF NOT EXISTS idx_order_paid_time_reconciliation_status
ON order_paid_time_reconciliation_cases(status, created_at);

INSERT INTO order_paid_time_reconciliation_cases (
    case_id, order_id, order_no, app_id, original_paid_at,
    reason, status, resolution_reason, resolved_by, resolved_at, created_at, updated_at
)
SELECT o.order_id, o.order_id, o.order_no, o.app_id, o.paid_at::text,
       'historical paid_at timezone/source cannot be proven', 'pending', '', '', NULL,
       CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM orders AS o
WHERE o.paid_at IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM order_paid_time_reconciliation_cases AS c
      WHERE c.order_id = o.order_id
  )
ON CONFLICT (order_id) DO NOTHING;
