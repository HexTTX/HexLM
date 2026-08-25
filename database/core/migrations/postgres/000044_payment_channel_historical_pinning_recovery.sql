UPDATE orders AS target
SET payment_channel_id = NULL
FROM payment_channels AS channel
WHERE channel.id = target.payment_channel_id
  AND channel.created_at > COALESCE(target.paid_at, target.created_at);

UPDATE orders AS target
SET payment_channel_id = channel.id
FROM apps AS app
JOIN payment_channels AS channel ON channel.user_id = app.user_id
WHERE target.app_id = app.app_id
  AND target.payment_channel_id IS NULL
  AND channel.code = target.payment_method
  AND channel.created_at <= COALESCE(target.paid_at, target.created_at)
  AND (channel.deleted_at IS NULL OR channel.deleted_at > COALESCE(target.paid_at, target.created_at))
  AND NOT EXISTS (
      SELECT 1
      FROM payment_channel_reconciliation_cases AS reconciliation_case
      WHERE reconciliation_case.order_id = target.order_id
  )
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
       'historical payment channel identity cannot be proved for the order time', 'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM orders AS o
WHERE o.payment_channel_id IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM payment_channel_reconciliation_cases AS c WHERE c.order_id = o.order_id
  )
ON CONFLICT (order_id) DO NOTHING;
