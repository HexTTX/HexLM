-- Cloud variables, hosted links, the credential vault and telemetry events for terminals.
-- AutoMigrate may already have created them; every CREATE is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.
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
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_cloud_var_entries_key (app_id, scope, end_user_id, var_key)
);
CREATE TABLE IF NOT EXISTS link_host_entries (
    entry_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    link_key VARCHAR(255) NOT NULL,
    target_url TEXT NOT NULL,
    required_feat VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_link_host_entries_key (app_id, link_key)
);
CREATE TABLE IF NOT EXISTS cred_host_entries (
    entry_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    cred_key VARCHAR(255) NOT NULL,
    fields_cipher TEXT NOT NULL,
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_cred_host_entries_key (app_id, end_user_id, cred_key)
);
CREATE TABLE IF NOT EXISTS telemetry_events (
    event_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    feat_code VARCHAR(255) NOT NULL DEFAULT '',
    extra TEXT NOT NULL,
    occurred_at DATETIME(3) NOT NULL,
    ingested_at DATETIME(3) NOT NULL,
    INDEX idx_telemetry_events_app_ingested (app_id, ingested_at),
    INDEX idx_telemetry_events_app_type (app_id, event_type, ingested_at),
    INDEX idx_telemetry_events_app_user (app_id, end_user_id),
    INDEX idx_telemetry_events_ingested (ingested_at)
);
DROP TABLE IF EXISTS user_storage;
DROP TABLE IF EXISTS cloud_config_key_reconciliation_cases;
DROP TABLE IF EXISTS cloud_configs;
