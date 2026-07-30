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

INSERT INTO cloud_config_key_reconciliation_cases (
    app_id, config_key, config_ids, status, created_at, updated_at
)
SELECT app_id, key, string_agg(id::text, ',' ORDER BY id), 'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM cloud_configs
WHERE status = 'active' AND deleted_at IS NULL
GROUP BY app_id, key
HAVING COUNT(*) > 1
ON CONFLICT (app_id, config_key) DO NOTHING;

UPDATE cloud_configs AS config
SET status = 'inactive', client_visible_key = NULL, updated_at = CURRENT_TIMESTAMP
FROM cloud_config_key_reconciliation_cases AS reconciliation_case
WHERE reconciliation_case.app_id = config.app_id
    AND reconciliation_case.config_key = config.key
    AND reconciliation_case.status = 'pending'
    AND config.status = 'active'
    AND config.deleted_at IS NULL;

UPDATE cloud_configs
SET client_visible_key = key, updated_at = CURRENT_TIMESTAMP
WHERE status = 'active'
    AND deleted_at IS NULL
    AND client_visible_key IS NULL;

UPDATE cloud_configs
SET client_visible_key = NULL, updated_at = CURRENT_TIMESTAMP
WHERE (status <> 'active' OR deleted_at IS NOT NULL)
    AND client_visible_key IS NOT NULL;

CREATE UNIQUE INDEX idx_cloud_configs_app_visible_key
ON cloud_configs(app_id, client_visible_key);
