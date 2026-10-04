-- Outbound events: each line's endpoint for its owner's own systems, and the events on their way
-- there with their tries and last result.
-- AutoMigrate may already have made all of it; each statement is a no-op then. MySQL
-- has no CREATE INDEX IF NOT EXISTS, so the table indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS webhook_configs (
    config_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    endpoint_url VARCHAR(512) NOT NULL,
    signing_secret LONGTEXT NOT NULL,
    events LONGTEXT NOT NULL,
    status VARCHAR(16) NOT NULL,
    fail_streak BIGINT NOT NULL DEFAULT 0,
    paused_until DATETIME(3),
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_webhook_configs_app (app_id)
);
CREATE TABLE IF NOT EXISTS webhook_event_deliveries (
    event_id VARCHAR(64) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    config_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(32) NOT NULL,
    payload LONGTEXT NOT NULL,
    attempts BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL,
    next_retry_at DATETIME(3),
    last_attempt_at DATETIME(3),
    last_result VARCHAR(255) NOT NULL DEFAULT '',
    created_at DATETIME(3) NOT NULL,
    INDEX idx_webhook_event_deliveries_app_created (app_id, created_at),
    INDEX idx_webhook_event_deliveries_config (config_id),
    INDEX idx_webhook_event_deliveries_due (status, next_retry_at)
);
