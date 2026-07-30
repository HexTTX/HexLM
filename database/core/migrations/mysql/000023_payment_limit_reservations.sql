CREATE TABLE IF NOT EXISTS payment_limit_buckets (
    business_date VARCHAR(10) NOT NULL,
    scope_type VARCHAR(20) NOT NULL,
    scope_key VARCHAR(100) NOT NULL,
    reserved_amount BIGINT NOT NULL DEFAULT 0,
    settled_amount BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (business_date, scope_type, scope_key)
);

CREATE INDEX idx_payment_limit_buckets_date_scope
ON payment_limit_buckets(business_date, scope_type);

CREATE TABLE IF NOT EXISTS payment_limit_reservations (
    order_id VARCHAR(36) PRIMARY KEY,
    order_no VARCHAR(32) NOT NULL,
    business_date VARCHAR(10) NOT NULL,
    buyer_scope_key VARCHAR(100) NOT NULL,
    channel_scope_key VARCHAR(100) NOT NULL,
    platform_scope_key VARCHAR(100) NOT NULL,
    amount_fen BIGINT NOT NULL,
    status VARCHAR(20) NOT NULL,
	 failure_reason VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    UNIQUE KEY idx_payment_limit_reservations_order_no (order_no),
    KEY idx_payment_limit_reservations_date_status (business_date, status)
);
