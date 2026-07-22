CREATE TABLE IF NOT EXISTS promotion_usages (
    usage_id VARCHAR(36) PRIMARY KEY,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    consumed_at DATETIME(6) NULL,
    released_at DATETIME(6) NULL,
    promotion_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    order_id VARCHAR(36) NOT NULL,
    buyer_key VARCHAR(64) NOT NULL DEFAULT '',
    discount_amount DECIMAL(10,2) NOT NULL DEFAULT 0,
    gift_time INT NOT NULL DEFAULT 0,
    gift_points INT NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL
);

CREATE UNIQUE INDEX idx_promotion_usages_order_id
ON promotion_usages(order_id);

CREATE INDEX idx_promotion_usages_promotion_buyer_status
ON promotion_usages(promotion_id, buyer_key, status);

CREATE INDEX idx_promotion_usages_app_id
ON promotion_usages(app_id);
