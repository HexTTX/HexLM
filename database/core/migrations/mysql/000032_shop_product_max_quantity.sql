CREATE TABLE IF NOT EXISTS product_legacy_limit_review_cases (
    product_id VARCHAR(36) NOT NULL,
    legacy_limit_per_user INT NULL,
    reason VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (product_id)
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
    product_id,
    limit_per_user,
    'legacy cumulative purchase limit requires manual review',
    'pending',
    CURRENT_TIMESTAMP(6),
    CURRENT_TIMESTAMP(6)
FROM products
WHERE limit_per_user > 0
ON DUPLICATE KEY UPDATE product_id = VALUES(product_id);

CREATE TABLE IF NOT EXISTS product_legacy_restriction_migration_audits (
    migration_version BIGINT NOT NULL,
    audit_kind VARCHAR(64) NOT NULL,
    recorded_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (migration_version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO product_legacy_restriction_migration_audits (
    migration_version,
    audit_kind,
    recorded_at
) VALUES (
    32,
    'legacy_limit_review_cases_captured',
    CURRENT_TIMESTAMP(6)
)
ON DUPLICATE KEY UPDATE migration_version = VALUES(migration_version);

ALTER TABLE products ADD COLUMN max_quantity_per_order INT NOT NULL DEFAULT 1;
UPDATE products SET max_quantity_per_order = 1
WHERE max_quantity_per_order < 1;
ALTER TABLE products DROP COLUMN limit_per_user;
