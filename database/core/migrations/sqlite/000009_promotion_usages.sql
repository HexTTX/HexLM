CREATE TABLE IF NOT EXISTS promotion_usages (
    usage_id TEXT PRIMARY KEY,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    consumed_at DATETIME,
    released_at DATETIME,
    promotion_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    order_id VARCHAR(36) NOT NULL,
    buyer_key VARCHAR(64) NOT NULL DEFAULT '',
    discount_amount DECIMAL(10,2) NOT NULL DEFAULT 0,
    gift_time INTEGER NOT NULL DEFAULT 0,
    gift_points INTEGER NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_promotion_usages_order_id
ON promotion_usages(order_id);

CREATE INDEX IF NOT EXISTS idx_promotion_usages_promotion_buyer_status
ON promotion_usages(promotion_id, buyer_key, status);

CREATE INDEX IF NOT EXISTS idx_promotion_usages_app_id
ON promotion_usages(app_id);
