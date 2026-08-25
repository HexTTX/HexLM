CREATE TABLE IF NOT EXISTS product_legacy_limit_review_cases (
    product_id VARCHAR(36) PRIMARY KEY,
    legacy_limit_per_user INTEGER,
    reason VARCHAR(255) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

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
    NOW(),
    NOW()
FROM products
WHERE limit_per_user > 0
ON CONFLICT (product_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS product_legacy_restriction_migration_audits (
    migration_version BIGINT PRIMARY KEY,
    audit_kind VARCHAR(64) NOT NULL,
    recorded_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

INSERT INTO product_legacy_restriction_migration_audits (
    migration_version,
    audit_kind,
    recorded_at
) VALUES (
    32,
    'legacy_limit_review_cases_captured',
    NOW()
)
ON CONFLICT (migration_version) DO NOTHING;

ALTER TABLE products ADD COLUMN max_quantity_per_order INTEGER NOT NULL DEFAULT 1;
UPDATE products SET max_quantity_per_order = 1
WHERE max_quantity_per_order < 1;
ALTER TABLE products DROP COLUMN limit_per_user;
