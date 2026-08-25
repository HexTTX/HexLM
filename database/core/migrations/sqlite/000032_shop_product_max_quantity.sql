CREATE TABLE IF NOT EXISTS product_legacy_limit_review_cases (
    product_id TEXT PRIMARY KEY,
    legacy_limit_per_user INTEGER,
    reason TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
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
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
FROM products
WHERE limit_per_user > 0
ON CONFLICT(product_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS product_legacy_restriction_migration_audits (
    migration_version INTEGER PRIMARY KEY,
    audit_kind TEXT NOT NULL,
    recorded_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO product_legacy_restriction_migration_audits (
    migration_version,
    audit_kind,
    recorded_at
) VALUES (
    32,
    'legacy_limit_review_cases_captured',
    CURRENT_TIMESTAMP
)
ON CONFLICT(migration_version) DO NOTHING;

ALTER TABLE products ADD COLUMN max_quantity_per_order INTEGER NOT NULL DEFAULT 1;
UPDATE products SET max_quantity_per_order = 1
WHERE max_quantity_per_order < 1;
ALTER TABLE products DROP COLUMN limit_per_user;
