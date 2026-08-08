ALTER TABLE orders ADD COLUMN shop_contract_version INTEGER NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN expires_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE orders ADD COLUMN currency VARCHAR(3) NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN total_amount_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN payment_provider VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN payment_channel_snapshot_encrypted TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN payment_channel_snapshot_fingerprint VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN cancel_reason VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN payment_init_status VARCHAR(20) NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN payment_payload_encrypted TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN payment_init_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN payment_next_check_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE orders ADD COLUMN payment_claim_token VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN payment_claimed_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE orders ADD COLUMN payment_claim_expires_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE orders ADD COLUMN payment_init_error TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN lifecycle_fence BIGINT NOT NULL DEFAULT 0;

ALTER TABLE refunds ADD COLUMN currency VARCHAR(3) NOT NULL DEFAULT '';
ALTER TABLE refunds ADD COLUMN refund_amount_minor BIGINT NOT NULL DEFAULT 0;
ALTER TABLE refunds ADD COLUMN shop_order_key VARCHAR(36);
ALTER TABLE refunds ADD COLUMN claim_token VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE refunds ADD COLUMN claimed_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE refunds ADD COLUMN claim_expires_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE refunds ADD COLUMN lifecycle_fence BIGINT NOT NULL DEFAULT 0;

ALTER TABLE apps ADD COLUMN lifecycle_state VARCHAR(20) NOT NULL DEFAULT 'active';
ALTER TABLE apps ADD COLUMN lifecycle_fence BIGINT NOT NULL DEFAULT 0;
ALTER TABLE apps ADD COLUMN lifecycle_claim_token VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE apps ADD COLUMN lifecycle_claimed_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE apps ADD COLUMN lifecycle_claim_expires_at TIMESTAMP WITH TIME ZONE;

ALTER TABLE cards ADD COLUMN source_fulfillment_id VARCHAR(36);
ALTER TABLE cards ADD COLUMN source VARCHAR(20) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS shop_order_accesses (
    access_id VARCHAR(36) PRIMARY KEY,
    order_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    email_ciphertext TEXT NOT NULL DEFAULT '',
    email_digest VARCHAR(64) NOT NULL DEFAULT '',
    email_preview VARCHAR(255) NOT NULL DEFAULT '',
    query_password_hash TEXT NOT NULL DEFAULT '',
    recovery_generation_id VARCHAR(64) NOT NULL DEFAULT '',
    recovery_code_expires_at TIMESTAMP WITH TIME ZONE,
    recovery_code_consumed_at TIMESTAMP WITH TIME ZONE,
    recovery_code_send_count INTEGER NOT NULL DEFAULT 0,
    recovery_code_send_window_started_at TIMESTAMP WITH TIME ZONE,
    recovery_code_failed_attempts INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_shop_order_access_order ON shop_order_accesses(order_id);
CREATE INDEX IF NOT EXISTS idx_shop_order_access_app ON shop_order_accesses(app_id);
CREATE INDEX IF NOT EXISTS idx_shop_order_access_email_digest ON shop_order_accesses(email_digest);
CREATE INDEX IF NOT EXISTS idx_shop_order_access_recovery ON shop_order_accesses(recovery_generation_id);
CREATE INDEX IF NOT EXISTS idx_shop_order_access_recovery_expires ON shop_order_accesses(recovery_code_expires_at);

CREATE TABLE IF NOT EXISTS shop_order_sessions (
    session_id VARCHAR(36) PRIMARY KEY,
    order_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    token_hash VARCHAR(64) NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    revoked_at TIMESTAMP WITH TIME ZONE,
    last_used_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_shop_order_sessions_token_hash ON shop_order_sessions(token_hash);
CREATE INDEX IF NOT EXISTS idx_shop_order_sessions_order ON shop_order_sessions(order_id);
CREATE INDEX IF NOT EXISTS idx_shop_order_sessions_app ON shop_order_sessions(app_id);
CREATE INDEX IF NOT EXISTS idx_shop_order_sessions_expiry ON shop_order_sessions(expires_at);
CREATE INDEX IF NOT EXISTS idx_shop_order_sessions_revoked_at ON shop_order_sessions(revoked_at);

CREATE TABLE IF NOT EXISTS shop_payment_receipts (
    receipt_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    order_id VARCHAR(36) NOT NULL,
    provider VARCHAR(32) NOT NULL,
    payment_channel_id VARCHAR(36) NOT NULL,
    channel_scope VARCHAR(128) NOT NULL,
    trade_no VARCHAR(128) NOT NULL,
    currency VARCHAR(3) NOT NULL,
    amount_minor BIGINT NOT NULL,
    receipt_key VARCHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    paid_at TIMESTAMP WITH TIME ZONE,
    verified_at TIMESTAMP WITH TIME ZONE,
    verified_by VARCHAR(36) NOT NULL DEFAULT '',
    failure_reason VARCHAR(255) NOT NULL DEFAULT '',
    lifecycle_fence BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_shop_payment_receipts_order ON shop_payment_receipts(order_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_shop_payment_receipts_key ON shop_payment_receipts(receipt_key);
CREATE INDEX IF NOT EXISTS idx_shop_payment_receipts_app ON shop_payment_receipts(app_id);
CREATE INDEX IF NOT EXISTS idx_shop_payment_receipts_channel ON shop_payment_receipts(payment_channel_id);
CREATE INDEX IF NOT EXISTS idx_shop_payment_receipts_provider_trade ON shop_payment_receipts(provider, trade_no);
CREATE INDEX IF NOT EXISTS idx_shop_payment_receipts_status ON shop_payment_receipts(status);

CREATE TABLE IF NOT EXISTS order_fulfillments (
    fulfillment_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    order_id VARCHAR(36) NOT NULL,
    order_no VARCHAR(32) NOT NULL,
    card_id VARCHAR(36),
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    review_reason VARCHAR(255) NOT NULL DEFAULT '',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMP WITH TIME ZONE,
    claim_token VARCHAR(64) NOT NULL DEFAULT '',
    claimed_at TIMESTAMP WITH TIME ZONE,
    claim_expires_at TIMESTAMP WITH TIME ZONE,
    lifecycle_fence BIGINT NOT NULL DEFAULT 0,
    refund_freeze_id VARCHAR(36),
    last_error TEXT NOT NULL DEFAULT '',
    delivered_at TIMESTAMP WITH TIME ZONE,
    revoked_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_order_fulfillment_order ON order_fulfillments(order_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_order_fulfillment_card ON order_fulfillments(card_id);
CREATE INDEX IF NOT EXISTS idx_order_fulfillment_app ON order_fulfillments(app_id);
CREATE INDEX IF NOT EXISTS idx_order_fulfillment_order_no ON order_fulfillments(order_no);
CREATE INDEX IF NOT EXISTS idx_order_fulfillment_status ON order_fulfillments(status);
CREATE INDEX IF NOT EXISTS idx_order_fulfillment_due ON order_fulfillments(next_attempt_at);
CREATE INDEX IF NOT EXISTS idx_order_fulfillment_claim ON order_fulfillments(claim_token);
CREATE INDEX IF NOT EXISTS idx_order_fulfillment_claim_expires ON order_fulfillments(claim_expires_at);
CREATE INDEX IF NOT EXISTS idx_order_fulfillments_refund_freeze ON order_fulfillments(refund_freeze_id);

CREATE TABLE IF NOT EXISTS shop_notification_deliveries (
    delivery_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    order_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    generation_id VARCHAR(64) NOT NULL,
    message_id VARCHAR(255) NOT NULL DEFAULT '',
    template_id VARCHAR(64) NOT NULL DEFAULT '',
    recipient_preview VARCHAR(255) NOT NULL DEFAULT '',
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMP WITH TIME ZONE,
    claim_token VARCHAR(64) NOT NULL DEFAULT '',
    claimed_at TIMESTAMP WITH TIME ZONE,
    claim_expires_at TIMESTAMP WITH TIME ZONE,
    lifecycle_fence BIGINT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    sent_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_shop_notification_deliveries_event_generation
ON shop_notification_deliveries(order_id, event_type, generation_id);
CREATE INDEX IF NOT EXISTS idx_shop_notification_deliveries_app ON shop_notification_deliveries(app_id);
CREATE INDEX IF NOT EXISTS idx_shop_notification_deliveries_order ON shop_notification_deliveries(order_id);
CREATE INDEX IF NOT EXISTS idx_shop_notification_deliveries_status ON shop_notification_deliveries(status);
CREATE INDEX IF NOT EXISTS idx_shop_notification_deliveries_due ON shop_notification_deliveries(next_attempt_at);
CREATE INDEX IF NOT EXISTS idx_shop_notification_deliveries_claim ON shop_notification_deliveries(claim_token);
CREATE INDEX IF NOT EXISTS idx_shop_notification_deliveries_claim_expires ON shop_notification_deliveries(claim_expires_at);

CREATE UNIQUE INDEX IF NOT EXISTS idx_refunds_shop_order_key ON refunds(shop_order_key);
CREATE INDEX IF NOT EXISTS idx_refunds_claim_token ON refunds(claim_token);
CREATE INDEX IF NOT EXISTS idx_refunds_claim_expires_at ON refunds(claim_expires_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_cards_source_fulfillment_id ON cards(source_fulfillment_id);
CREATE INDEX IF NOT EXISTS idx_orders_shop_contract_version ON orders(shop_contract_version);
CREATE INDEX IF NOT EXISTS idx_orders_expires_at ON orders(expires_at);
CREATE INDEX IF NOT EXISTS idx_orders_payment_init_status ON orders(payment_init_status);
CREATE INDEX IF NOT EXISTS idx_orders_payment_next_check_at ON orders(payment_next_check_at);
CREATE INDEX IF NOT EXISTS idx_orders_payment_claim_token ON orders(payment_claim_token);
CREATE INDEX IF NOT EXISTS idx_orders_payment_claim_expires_at ON orders(payment_claim_expires_at);
CREATE INDEX IF NOT EXISTS idx_apps_lifecycle_state ON apps(lifecycle_state);
CREATE INDEX IF NOT EXISTS idx_apps_lifecycle_claim_token ON apps(lifecycle_claim_token);
CREATE INDEX IF NOT EXISTS idx_apps_lifecycle_claim_expires_at ON apps(lifecycle_claim_expires_at);
CREATE INDEX IF NOT EXISTS idx_cards_source ON cards(source);
