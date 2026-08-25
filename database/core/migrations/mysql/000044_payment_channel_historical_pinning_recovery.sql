UPDATE orders AS target
JOIN payment_channels AS channel ON channel.id = target.payment_channel_id
SET target.payment_channel_id = NULL
WHERE channel.created_at > COALESCE(target.paid_at, target.created_at);

UPDATE orders AS target
JOIN apps AS app ON app.app_id = target.app_id
JOIN payment_channels AS channel ON channel.user_id = app.user_id
LEFT JOIN payment_channel_reconciliation_cases AS reconciliation_case ON reconciliation_case.order_id = target.order_id
SET target.payment_channel_id = channel.id
WHERE target.payment_channel_id IS NULL
  AND reconciliation_case.order_id IS NULL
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
       'historical payment channel identity cannot be proved for the order time', 'pending', CURRENT_TIMESTAMP(6), CURRENT_TIMESTAMP(6)
FROM orders AS o
LEFT JOIN payment_channel_reconciliation_cases AS c ON c.order_id = o.order_id
WHERE o.payment_channel_id IS NULL
  AND c.order_id IS NULL;
