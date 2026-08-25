UPDATE orders
SET payment_channel_id = NULL
WHERE payment_channel_id IN (
    SELECT channel.id
    FROM payment_channels AS channel
    WHERE channel.created_at > COALESCE(orders.paid_at, orders.created_at)
);

UPDATE orders
SET payment_channel_id = (
    SELECT channel.id
    FROM apps AS app
    JOIN payment_channels AS channel ON channel.user_id = app.user_id
    WHERE app.app_id = orders.app_id
      AND channel.code = orders.payment_method
      AND channel.created_at <= COALESCE(orders.paid_at, orders.created_at)
      AND (channel.deleted_at IS NULL OR channel.deleted_at > COALESCE(orders.paid_at, orders.created_at))
      AND NOT EXISTS (
          SELECT 1
          FROM payment_channel_reconciliation_cases AS reconciliation_case
          WHERE reconciliation_case.order_id = orders.order_id
      )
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
       'historical payment channel identity cannot be proved for the order time', 'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM orders AS o
WHERE o.payment_channel_id IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM payment_channel_reconciliation_cases AS c WHERE c.order_id = o.order_id
  );
