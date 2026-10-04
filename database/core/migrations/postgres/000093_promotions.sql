-- Promotions: coupons and limited-time sales on a line's price rows, and on each purchase the
-- coupon or sale it took and how much that took off.
-- AutoMigrate may already have made all of it; each statement is a no-op or skipped then.
CREATE TABLE IF NOT EXISTS coupons (
    coupon_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    code VARCHAR(32) NOT NULL,
    name VARCHAR(64) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    off_minor BIGINT,
    rate_bps BIGINT,
    cap_minor BIGINT,
    min_spend_minor BIGINT,
    price_ids TEXT,
    total_limit BIGINT,
    per_user_limit BIGINT,
    used_count BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL,
    start_at TIMESTAMP WITH TIME ZONE NOT NULL,
    end_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_coupons_app_code ON coupons(app_id, code);
CREATE TABLE IF NOT EXISTS price_sales (
    sale_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    name VARCHAR(64) NOT NULL,
    rate_bps BIGINT NOT NULL,
    price_ids TEXT,
    start_at TIMESTAMP WITH TIME ZONE NOT NULL,
    end_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_price_sales_app_end ON price_sales(app_id, end_at);
ALTER TABLE purchases ADD COLUMN discount_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE purchases ADD COLUMN coupon_id VARCHAR(36);
ALTER TABLE purchases ADD COLUMN sale_id VARCHAR(36);
CREATE INDEX IF NOT EXISTS idx_purchases_coupon ON purchases(coupon_id);
