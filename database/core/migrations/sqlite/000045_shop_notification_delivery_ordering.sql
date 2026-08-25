ALTER TABLE shop_notification_deliveries ADD COLUMN generation_sequence INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS shop_notification_delivery_sequences (
    order_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    next_sequence INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (order_id, event_type)
);

UPDATE shop_notification_deliveries AS target
SET generation_sequence = (
    SELECT COUNT(*)
    FROM shop_notification_deliveries AS prior
    WHERE prior.order_id = target.order_id
      AND prior.event_type = target.event_type
      AND (
          (prior.created_at IS NULL AND target.created_at IS NOT NULL)
          OR (prior.created_at IS NOT NULL AND target.created_at IS NOT NULL AND prior.created_at < target.created_at)
          OR ((prior.created_at = target.created_at OR (prior.created_at IS NULL AND target.created_at IS NULL)) AND prior.delivery_id <= target.delivery_id)
      )
)
WHERE target.generation_sequence = 0;

INSERT OR IGNORE INTO shop_notification_delivery_sequences (order_id, event_type, next_sequence)
SELECT delivery.order_id, delivery.event_type, MAX(delivery.generation_sequence) + 1
FROM shop_notification_deliveries AS delivery
WHERE NOT EXISTS (
    SELECT 1
    FROM shop_notification_delivery_sequences AS existing
    WHERE existing.order_id = delivery.order_id
      AND existing.event_type = delivery.event_type
)
GROUP BY delivery.order_id, delivery.event_type;

CREATE INDEX IF NOT EXISTS idx_shop_notification_deliveries_generation
ON shop_notification_deliveries(order_id, event_type, generation_sequence);
