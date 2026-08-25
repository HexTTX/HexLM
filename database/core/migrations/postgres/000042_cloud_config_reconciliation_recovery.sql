ALTER TABLE cloud_configs ADD COLUMN client_visible_key VARCHAR(100) NULL;

CREATE TABLE IF NOT EXISTS cloud_config_key_reconciliation_cases (
    app_id VARCHAR(36) NOT NULL,
    config_key VARCHAR(100) NOT NULL,
    config_ids TEXT NOT NULL,
    status VARCHAR(20) NOT NULL,
    resolved_config_id VARCHAR(36) NULL,
    resolved_by_user_id VARCHAR(36) NULL,
    resolved_at TIMESTAMP WITH TIME ZONE NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (app_id, config_key)
);
