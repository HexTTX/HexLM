ALTER TABLE cloud_configs ADD COLUMN client_visible_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL;

CREATE TABLE IF NOT EXISTS cloud_config_key_reconciliation_cases (
    app_id VARCHAR(36) NOT NULL,
    config_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    config_ids TEXT NOT NULL,
    status VARCHAR(20) NOT NULL,
    resolved_config_id VARCHAR(36) NULL,
    resolved_by_user_id VARCHAR(36) NULL,
    resolved_at DATETIME NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    PRIMARY KEY (app_id, config_key)
);

ALTER TABLE cloud_configs MODIFY COLUMN client_visible_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL;

ALTER TABLE cloud_config_key_reconciliation_cases MODIFY COLUMN config_key VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL;

INSERT INTO cloud_config_key_reconciliation_cases (
    app_id, config_key, config_ids, status, created_at, updated_at
)
SELECT app_id, CONVERT(`key` USING utf8mb4) COLLATE utf8mb4_bin, GROUP_CONCAT(id ORDER BY id SEPARATOR ','), 'pending', UTC_TIMESTAMP(), UTC_TIMESTAMP()
FROM cloud_configs
WHERE status = 'active' AND deleted_at IS NULL
GROUP BY app_id, CONVERT(`key` USING utf8mb4) COLLATE utf8mb4_bin
HAVING COUNT(*) > 1
ON DUPLICATE KEY UPDATE app_id = VALUES(app_id);

UPDATE cloud_configs AS config
INNER JOIN cloud_config_key_reconciliation_cases AS reconciliation_case
    ON reconciliation_case.app_id = config.app_id
    AND reconciliation_case.config_key = CONVERT(config.`key` USING utf8mb4) COLLATE utf8mb4_bin
    AND reconciliation_case.status = 'pending'
SET config.status = 'inactive', config.client_visible_key = NULL, config.updated_at = UTC_TIMESTAMP()
WHERE config.status = 'active' AND config.deleted_at IS NULL;

UPDATE cloud_configs
SET client_visible_key = `key`, updated_at = UTC_TIMESTAMP()
WHERE status = 'active'
    AND deleted_at IS NULL
    AND client_visible_key IS NULL;

UPDATE cloud_configs
SET client_visible_key = NULL, updated_at = UTC_TIMESTAMP()
WHERE (status <> 'active' OR deleted_at IS NOT NULL)
    AND client_visible_key IS NOT NULL;

CREATE UNIQUE INDEX idx_cloud_configs_app_visible_key
ON cloud_configs(app_id, client_visible_key);
