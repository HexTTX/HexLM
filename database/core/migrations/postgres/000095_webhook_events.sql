-- Outbound events: each line's endpoint for its owner's own systems, and the events on their way
-- there with their tries and last result.
-- AutoMigrate may already have made all of it; each statement is a no-op then.
CREATE TABLE IF NOT EXISTS webhook_configs (
    config_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    endpoint_url VARCHAR(512) NOT NULL,
    signing_secret TEXT NOT NULL,
    events TEXT NOT NULL,
    status VARCHAR(16) NOT NULL,
    fail_streak BIGINT NOT NULL DEFAULT 0,
    paused_until TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE TABLE IF NOT EXISTS webhook_event_deliveries (
    event_id VARCHAR(64) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    config_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(32) NOT NULL,
    payload TEXT NOT NULL,
    attempts BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL,
    next_retry_at TIMESTAMP WITH TIME ZONE,
    last_attempt_at TIMESTAMP WITH TIME ZONE,
    last_result VARCHAR(255) NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL
);CREATE UNIQUE INDEX IF NOT EXISTS idx_webhook_configs_app ON webhook_configs(app_id);
CREATE INDEX IF NOT EXISTS idx_webhook_event_deliveries_app_created ON webhook_event_deliveries(app_id, created_at);
CREATE INDEX IF NOT EXISTS idx_webhook_event_deliveries_config ON webhook_event_deliveries(config_id);
CREATE INDEX IF NOT EXISTS idx_webhook_event_deliveries_due ON webhook_event_deliveries(status, next_retry_at);
