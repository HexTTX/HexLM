CREATE TABLE IF NOT EXISTS order_fulfillment_reconciliation_cases (
    case_id VARCHAR(36) PRIMARY KEY,
    order_id VARCHAR(36) NOT NULL,
    order_no VARCHAR(32) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    user_id VARCHAR(36) NOT NULL DEFAULT '',
    original_status VARCHAR(20) NOT NULL,
    reason VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    resolution_reason VARCHAR(500) NOT NULL DEFAULT '',
    resolved_by VARCHAR(36) NOT NULL DEFAULT '',
    resolved_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_order_fulfillment_reconciliation_order
ON order_fulfillment_reconciliation_cases(order_id);

CREATE INDEX IF NOT EXISTS idx_order_fulfillment_reconciliation_status
ON order_fulfillment_reconciliation_cases(status, created_at);

INSERT INTO order_fulfillment_reconciliation_cases (
    case_id, order_id, order_no, app_id, user_id, original_status,
    reason, status, resolution_reason, resolved_by, resolved_at, created_at, updated_at
)
SELECT o.order_id, o.order_id, o.order_no, o.app_id, COALESCE(o.user_id, ''), o.status,
       'historical fulfillment terminal order has no order balance ledger', 'pending', '', '', NULL,
       CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM orders AS o
WHERE o.status IN ('delivered', 'completed')
  AND BTRIM(COALESCE(o.user_id, '')) <> ''
  AND NOT EXISTS (
      SELECT 1 FROM balance_logs AS b
      WHERE b.related_type = 'order'
        AND b.related_id = o.order_id
        AND b.type = 'recharge'
  )
  AND NOT EXISTS (
      SELECT 1 FROM order_fulfillment_reconciliation_cases AS c
      WHERE c.order_id = o.order_id
  )
ON CONFLICT (order_id) DO NOTHING;
