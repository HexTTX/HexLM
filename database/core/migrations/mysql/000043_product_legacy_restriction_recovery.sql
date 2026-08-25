CREATE TABLE IF NOT EXISTS product_legacy_limit_review_cases (
    product_id VARCHAR(36) NOT NULL,
    legacy_limit_per_user INT NULL,
    reason VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (product_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS product_legacy_restriction_migration_audits (
    migration_version BIGINT NOT NULL,
    audit_kind VARCHAR(64) NOT NULL,
    recorded_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (migration_version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO product_legacy_limit_review_cases (
    product_id,
    legacy_limit_per_user,
    reason,
    status,
    created_at,
    updated_at
)
SELECT
    p.product_id,
    NULL,
    'legacy cumulative purchase limit was removed before capture records existed',
    'pending',
    CURRENT_TIMESTAMP(6),
    CURRENT_TIMESTAMP(6)
FROM products AS p
JOIN schema_migrations AS m ON m.version = 32
WHERE p.created_at <= m.applied_at
  AND NOT EXISTS (
      SELECT 1
      FROM product_legacy_restriction_migration_audits AS a
      WHERE a.migration_version = 32
        AND a.audit_kind = 'legacy_limit_review_cases_captured'
  )
  AND NOT EXISTS (
      SELECT 1
      FROM product_legacy_limit_review_cases AS c
      WHERE c.product_id = p.product_id
  )
ON DUPLICATE KEY UPDATE product_id = VALUES(product_id);

UPDATE supply_orders AS so
SET so.snapshot_status = 'manual_review',
    so.snapshot_source = 'self'
WHERE so.status IN ('pending', 'failed')
  AND NOT COALESCE(
      (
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
      ),
      FALSE
  );
