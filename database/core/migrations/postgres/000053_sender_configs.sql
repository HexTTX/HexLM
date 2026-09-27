-- The owner's email and SMS sending services.
-- AutoMigrate may already have created them; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS sender_configs (
    id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    user_id VARCHAR(36) NOT NULL,
    channel VARCHAR(16) NOT NULL,
    provider VARCHAR(16) NOT NULL,
    name VARCHAR(50) NOT NULL,
    sender_name VARCHAR(100) NOT NULL DEFAULT '',
    endpoint VARCHAR(255) NOT NULL DEFAULT '',
    port VARCHAR(8) NOT NULL DEFAULT '',
    account VARCHAR(255) NOT NULL DEFAULT '',
    access_key TEXT NOT NULL,
    secret TEXT NOT NULL,
    template_id VARCHAR(100) NOT NULL DEFAULT '',
    app_id VARCHAR(100) NOT NULL DEFAULT '',
    region VARCHAR(50) NOT NULL DEFAULT '',
    template_var VARCHAR(50) NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_sender_configs_owner_channel ON sender_configs(user_id, channel);
