-- The payment flow: purchases record the order number sent to the channel, when the buyer picked
-- a way to pay, when money arrived and their hold on the daily cap; payment cases collect what a
-- person has to look at; cap buckets count each day's holds.
-- AutoMigrate may already have made all of it; those statements are skipped then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the purchase index is skipped where it exists and the new
-- tables carry their indexes inside CREATE TABLE.
ALTER TABLE purchases ADD COLUMN out_trade_no VARCHAR(24);
ALTER TABLE purchases ADD COLUMN pay_started_at DATETIME(3);
ALTER TABLE purchases ADD COLUMN paid_at DATETIME(3);
ALTER TABLE purchases ADD COLUMN cap_state VARCHAR(16) NOT NULL DEFAULT '';
CREATE UNIQUE INDEX idx_purchases_out_trade_no ON purchases(out_trade_no);
CREATE TABLE IF NOT EXISTS pay_cases (
    pay_case_id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    merchant_config_id VARCHAR(16) NOT NULL,
    app_id VARCHAR(36),
    purchase_id VARCHAR(18),
    kind VARCHAR(24) NOT NULL,
    found_by VARCHAR(16) NOT NULL,
    status VARCHAR(16) NOT NULL,
    out_trade_no VARCHAR(64) NOT NULL DEFAULT '',
    platform_txn_id VARCHAR(64) NOT NULL DEFAULT '',
    remote_amount_minor BIGINT,
    detail VARCHAR(500) NOT NULL DEFAULT '',
    resolution VARCHAR(500) NOT NULL DEFAULT '',
    resolved_by VARCHAR(36),
    resolved_at DATETIME(3),
    found_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_pay_cases_key (merchant_config_id, kind, out_trade_no, platform_txn_id),
    INDEX idx_pay_cases_owner_status (user_id, status),
    INDEX idx_pay_cases_purchase (purchase_id)
);
CREATE TABLE IF NOT EXISTS pay_cap_buckets (
    biz_date VARCHAR(10) NOT NULL,
    scope VARCHAR(16) NOT NULL,
    scope_key VARCHAR(80) NOT NULL,
    held_minor BIGINT NOT NULL DEFAULT 0,
    settled_minor BIGINT NOT NULL DEFAULT 0,
    updated_at DATETIME(3) NOT NULL,
    PRIMARY KEY (biz_date, scope, scope_key)
);
