CREATE TABLE IF NOT EXISTS refunds (
    refund_id VARCHAR(36) PRIMARY KEY,
    order_id VARCHAR(36) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    refund_order_key VARCHAR(36)
);

ALTER TABLE refunds
ADD COLUMN refund_order_key VARCHAR(36);

UPDATE refunds
SET refund_order_key = order_id
WHERE status IN ('pending', 'processing', 'success')
  AND refund_order_key IS NULL
  AND refund_id = (
      SELECT MIN(candidate.refund_id)
      FROM refunds AS candidate
      WHERE candidate.order_id = refunds.order_id
        AND candidate.status IN ('pending', 'processing', 'success')
        AND candidate.refund_order_key IS NULL
  )
  AND NOT EXISTS (
      SELECT 1 FROM refunds AS existing
      WHERE existing.order_id = refunds.order_id
        AND existing.refund_order_key IS NOT NULL
  );

CREATE UNIQUE INDEX IF NOT EXISTS idx_refunds_active_order
ON refunds(refund_order_key);

CREATE TABLE IF NOT EXISTS refund_reconciliation_cases (
    case_id VARCHAR(36) PRIMARY KEY,
    order_id VARCHAR(36) NOT NULL,
    order_no VARCHAR(32) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    original_status VARCHAR(20) NOT NULL,
    payment_no VARCHAR(64) NOT NULL DEFAULT '',
    reason VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    refund_id VARCHAR(36) NOT NULL DEFAULT '',
    external_reference VARCHAR(128) NOT NULL DEFAULT '',
    resolution_reason VARCHAR(500) NOT NULL DEFAULT '',
    resolved_by VARCHAR(36) NOT NULL DEFAULT '',
    resolved_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_reconciliation_order
ON refund_reconciliation_cases(order_id);

CREATE INDEX IF NOT EXISTS idx_refund_reconciliation_status
ON refund_reconciliation_cases(status, created_at);

CREATE TABLE IF NOT EXISTS orders (
    order_id VARCHAR(36) PRIMARY KEY,
    order_no VARCHAR(32) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    payment_no VARCHAR(64) NOT NULL DEFAULT '',
    status VARCHAR(20) NOT NULL DEFAULT 'pending'
);

INSERT INTO refund_reconciliation_cases (
    case_id, order_id, order_no, app_id, original_status, payment_no,
    reason, status, refund_id, external_reference, resolution_reason,
    resolved_by, resolved_at, created_at, updated_at
)
SELECT o.order_id, o.order_id, o.order_no, o.app_id, o.status, COALESCE(o.payment_no, ''),
       'historical refund state has no successful settlement record', 'pending', '', '',
       '', '', NULL, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM orders o
WHERE o.status IN ('refunding', 'refunded', 'refund_failed')
  AND NOT EXISTS (
      SELECT 1 FROM refunds r
      WHERE r.order_id = o.order_id AND r.status = 'success'
  )
  AND NOT EXISTS (
      SELECT 1 FROM refund_reconciliation_cases c
      WHERE c.order_id = o.order_id
  );
