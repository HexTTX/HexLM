ALTER TABLE shop_notification_deliveries ADD COLUMN generation_sequence BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS shop_notification_delivery_sequences (
    order_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    next_sequence BIGINT NOT NULL DEFAULT 1,
    PRIMARY KEY (order_id, event_type)
);

UPDATE shop_notification_deliveries AS target
JOIN (
    SELECT current.delivery_id, COUNT(prior.delivery_id) AS generation_sequence
    FROM shop_notification_deliveries AS current
    JOIN shop_notification_deliveries AS prior
      ON prior.order_id = current.order_id
     AND prior.event_type = current.event_type
     AND (
         (prior.created_at IS NULL AND current.created_at IS NOT NULL)
         OR (prior.created_at IS NOT NULL AND current.created_at IS NOT NULL AND prior.created_at < current.created_at)
         OR ((prior.created_at = current.created_at OR (prior.created_at IS NULL AND current.created_at IS NULL)) AND prior.delivery_id <= current.delivery_id)
     )
    WHERE current.generation_sequence = 0
    GROUP BY current.delivery_id
) AS ranked ON ranked.delivery_id = target.delivery_id
SET target.generation_sequence = ranked.generation_sequence
WHERE target.generation_sequence = 0;

INSERT INTO shop_notification_delivery_sequences (order_id, event_type, next_sequence)
SELECT delivery.order_id, delivery.event_type, MAX(delivery.generation_sequence) + 1
FROM shop_notification_deliveries AS delivery
WHERE NOT EXISTS (
    SELECT 1
    FROM shop_notification_delivery_sequences AS existing
    WHERE existing.order_id = delivery.order_id
      AND existing.event_type = delivery.event_type
)
GROUP BY delivery.order_id, delivery.event_type;

CREATE INDEX idx_shop_notification_deliveries_generation
ON shop_notification_deliveries(order_id, event_type, generation_sequence);
