-- Cloud variables, hosted links, the credential vault and telemetry events for terminals.
-- AutoMigrate may already have created them; every CREATE is a no-op then.
-- The old line config table, its duplicate-key reconciliation cases and the per-user storage
-- table that pointed at a deleted user table go; cloud variables replace them, and there is no
-- data to carry over.
CREATE TABLE IF NOT EXISTS cloud_var_entries (
    entry_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    scope VARCHAR(8) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL DEFAULT '',
    var_key VARCHAR(255) NOT NULL,
    var_value TEXT NOT NULL,
    required_feat VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_cloud_var_entries_key ON cloud_var_entries(app_id, scope, end_user_id, var_key);
CREATE TABLE IF NOT EXISTS link_host_entries (
    entry_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    link_key VARCHAR(255) NOT NULL,
    target_url TEXT NOT NULL,
    required_feat VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_link_host_entries_key ON link_host_entries(app_id, link_key);
CREATE TABLE IF NOT EXISTS cred_host_entries (
    entry_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    cred_key VARCHAR(255) NOT NULL,
    fields_cipher TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_cred_host_entries_key ON cred_host_entries(app_id, end_user_id, cred_key);
CREATE TABLE IF NOT EXISTS telemetry_events (
    event_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    feat_code VARCHAR(255) NOT NULL DEFAULT '',
    extra TEXT NOT NULL,
    occurred_at TIMESTAMP WITH TIME ZONE NOT NULL,
    ingested_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_telemetry_events_app_ingested ON telemetry_events(app_id, ingested_at);
CREATE INDEX IF NOT EXISTS idx_telemetry_events_app_type ON telemetry_events(app_id, event_type, ingested_at);
CREATE INDEX IF NOT EXISTS idx_telemetry_events_app_user ON telemetry_events(app_id, end_user_id);
CREATE INDEX IF NOT EXISTS idx_telemetry_events_ingested ON telemetry_events(ingested_at);
DROP TABLE IF EXISTS user_storage;
DROP TABLE IF EXISTS cloud_config_key_reconciliation_cases;
DROP TABLE IF EXISTS cloud_configs;
