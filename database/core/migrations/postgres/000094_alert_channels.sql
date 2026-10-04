-- Alert channels: the console's push channels belong to the operator account that made them, and
-- their tables take the alert names so the line's outbound events can take the webhook ones.
-- AutoMigrate may already have made the new tables; the copy runs only where the old ones remain.
CREATE TABLE IF NOT EXISTS alert_channels (
    channel_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    deleted_at TIMESTAMP WITH TIME ZONE,
    name VARCHAR(80) NOT NULL,
    provider VARCHAR(32) NOT NULL,
    enabled BOOLEAN,
    status VARCHAR(20) DEFAULT 'active',
    min_level VARCHAR(20) DEFAULT 'warning',
    event_types TEXT,
    config_json TEXT,
    description VARCHAR(255),
    sort_order BIGINT DEFAULT 0,
    max_retries BIGINT DEFAULT 3,
    retry_strategy VARCHAR(20) DEFAULT 'quadratic',
    retry_interval_seconds BIGINT DEFAULT 60,
    max_retry_delay_seconds BIGINT DEFAULT 0,
    account_id VARCHAR(36),
    created_by VARCHAR(36),
    updated_by VARCHAR(36),
    last_test_at TIMESTAMP WITH TIME ZONE,
    last_error TEXT
);
CREATE TABLE IF NOT EXISTS alert_deliveries (
    delivery_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    deleted_at TIMESTAMP WITH TIME ZONE,
    channel_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(80) NOT NULL,
    level VARCHAR(20) NOT NULL,
    status VARCHAR(20) DEFAULT 'pending',
    payload_json TEXT,
    attempts BIGINT DEFAULT 0,
    next_retry_at TIMESTAMP WITH TIME ZONE,
    sent_at TIMESTAMP WITH TIME ZONE,
    claim_token VARCHAR(36),
    claimed_at TIMESTAMP WITH TIME ZONE,
    claim_expires_at TIMESTAMP WITH TIME ZONE,
    request_summary TEXT,
    response_status BIGINT DEFAULT 0,
    response_body_excerpt TEXT,
    error_message TEXT
);CREATE INDEX IF NOT EXISTS idx_alert_channels_account_id ON alert_channels(account_id);
CREATE INDEX IF NOT EXISTS idx_alert_deliveries_channel_id ON alert_deliveries(channel_id);
CREATE INDEX IF NOT EXISTS idx_alert_deliveries_status_created_at ON alert_deliveries(status, created_at);
CREATE INDEX IF NOT EXISTS idx_alert_deliveries_claim_expires_at ON alert_deliveries(claim_expires_at);INSERT INTO alert_channels (channel_id, created_at, updated_at, deleted_at, name, provider, enabled, status, min_level, event_types, config_json, description, sort_order, max_retries, retry_strategy, retry_interval_seconds, max_retry_delay_seconds, account_id, created_by, updated_by, last_test_at, last_error)
SELECT channel_id, created_at, updated_at, deleted_at, name, provider, enabled, status, min_level, event_types, config_json, description, sort_order, max_retries, retry_strategy, retry_interval_seconds, max_retry_delay_seconds, created_by, created_by, updated_by, last_test_at, last_error FROM webhook_channels;
INSERT INTO alert_deliveries (delivery_id, created_at, updated_at, deleted_at, channel_id, event_type, level, status, payload_json, attempts, next_retry_at, sent_at, claim_token, claimed_at, claim_expires_at, request_summary, response_status, response_body_excerpt, error_message)
SELECT delivery_id, created_at, updated_at, deleted_at, channel_id, event_type, level, status, payload_json, attempts, next_retry_at, sent_at, claim_token, claimed_at, claim_expires_at, request_summary, response_status, response_body_excerpt, error_message FROM webhook_deliveries;
DROP TABLE IF EXISTS webhook_deliveries;
DROP TABLE IF EXISTS webhook_channels;
