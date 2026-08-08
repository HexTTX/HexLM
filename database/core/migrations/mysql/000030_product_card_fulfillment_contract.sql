ALTER TABLE products ADD COLUMN card_usage_type VARCHAR(20) NOT NULL DEFAULT 'login';
ALTER TABLE products ADD COLUMN unbind_quota INT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN card_usage_type VARCHAR(20) NOT NULL DEFAULT 'login';
ALTER TABLE orders ADD COLUMN unbind_quota INT NOT NULL DEFAULT 0;
ALTER TABLE supply_orders ADD COLUMN card_usage_type VARCHAR(20) NOT NULL DEFAULT 'login';
ALTER TABLE supply_orders ADD COLUMN unbind_quota INT NOT NULL DEFAULT 0;
ALTER TABLE supply_orders ADD COLUMN snapshot_status VARCHAR(20) NOT NULL DEFAULT 'ready';
ALTER TABLE supply_orders ADD COLUMN snapshot_source VARCHAR(32) NOT NULL DEFAULT 'self';

UPDATE supply_orders AS so
JOIN products AS p
  ON p.product_id = so.product_id
 AND p.app_id = so.app_id
SET so.product_type = p.type,
    so.time_value = p.time_value,
    so.points_value = p.points_value,
    so.is_permanent = p.is_permanent,
    so.is_unlimited_points = p.is_unlimited_points,
    so.card_usage_type = p.card_usage_type,
    so.unbind_quota = p.unbind_quota,
    so.snapshot_status = 'ready',
    so.snapshot_source = 'legacy_product_backfill'
WHERE so.snapshot_status = 'ready'
  AND so.snapshot_source = 'self'
  AND so.status IN ('pending', 'failed')
  AND p.deleted_at IS NULL
  AND so.time_value = 0
  AND so.points_value = 0
  AND NOT so.is_permanent
  AND NOT so.is_unlimited_points
  AND so.unbind_quota = 0
  AND (
      (
          p.card_usage_type IN ('login', 'recharge')
          AND p.unbind_quota = 0
          AND NOT (p.is_permanent AND p.is_unlimited_points)
          AND (
              (
                  p.type = 'time'
                  AND p.points_value = 0
                  AND NOT p.is_unlimited_points
                  AND ((p.time_value > 0 AND NOT p.is_permanent) OR (p.time_value = 0 AND p.is_permanent))
              )
              OR (
                  p.type = 'points'
                  AND p.time_value = 0
                  AND NOT p.is_permanent
                  AND ((p.points_value > 0 AND NOT p.is_unlimited_points) OR (p.points_value = 0 AND p.is_unlimited_points))
              )
              OR (
                  p.type = 'combo'
                  AND p.time_value >= 0
                  AND p.points_value >= 0
                  AND (NOT p.is_permanent OR p.time_value = 0)
                  AND (NOT p.is_unlimited_points OR p.points_value = 0)
                  AND (p.time_value > 0 OR p.points_value > 0 OR p.is_permanent OR p.is_unlimited_points)
              )
          )
      )
      OR (
          p.type = 'unbind'
          AND p.card_usage_type = 'unbind'
          AND p.unbind_quota > 0
          AND p.time_value = 0
          AND p.points_value = 0
          AND NOT p.is_permanent
          AND NOT p.is_unlimited_points
      )
  );

UPDATE supply_orders AS so
SET so.snapshot_status = 'manual_review',
    so.snapshot_source = 'self'
WHERE so.snapshot_status = 'ready'
  AND so.snapshot_source = 'self'
  AND so.status IN ('pending', 'failed')
  AND NOT (
      (
          so.card_usage_type IN ('login', 'recharge')
          AND so.unbind_quota = 0
          AND NOT (so.is_permanent AND so.is_unlimited_points)
          AND (
              (
                  so.product_type = 'time'
                  AND so.points_value = 0
                  AND NOT so.is_unlimited_points
                  AND ((so.time_value > 0 AND NOT so.is_permanent) OR (so.time_value = 0 AND so.is_permanent))
              )
              OR (
                  so.product_type = 'points'
                  AND so.time_value = 0
                  AND NOT so.is_permanent
                  AND ((so.points_value > 0 AND NOT so.is_unlimited_points) OR (so.points_value = 0 AND so.is_unlimited_points))
              )
              OR (
                  so.product_type = 'combo'
                  AND so.time_value >= 0
                  AND so.points_value >= 0
                  AND (NOT so.is_permanent OR so.time_value = 0)
                  AND (NOT so.is_unlimited_points OR so.points_value = 0)
                  AND (so.time_value > 0 OR so.points_value > 0 OR so.is_permanent OR so.is_unlimited_points)
              )
          )
      )
      OR (
          so.product_type = 'unbind'
          AND so.card_usage_type = 'unbind'
          AND so.unbind_quota > 0
          AND so.time_value = 0
          AND so.points_value = 0
          AND NOT so.is_permanent
          AND NOT so.is_unlimited_points
      )
  );
