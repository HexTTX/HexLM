ALTER TABLE cloud_configs ADD COLUMN client_visible_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL;

CREATE TABLE IF NOT EXISTS cloud_config_key_reconciliation_cases (
    app_id VARCHAR(36) NOT NULL,
    config_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    config_ids TEXT NOT NULL,
    status VARCHAR(20) NOT NULL,
    resolved_config_id VARCHAR(36) NULL,
    resolved_by_user_id VARCHAR(36) NULL,
    resolved_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (app_id, config_key)
);

ALTER TABLE cloud_configs MODIFY COLUMN client_visible_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL;
ALTER TABLE cloud_config_key_reconciliation_cases MODIFY COLUMN config_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL;
