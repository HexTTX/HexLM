CREATE TABLE IF NOT EXISTS cloud_function_trigger_reconciliation_cases (
    cloud_function_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    user_id VARCHAR(36) NOT NULL,
    original_trigger_type VARCHAR(20) NOT NULL,
    original_trigger_config TEXT NOT NULL,
    reason VARCHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

INSERT INTO cloud_function_trigger_reconciliation_cases (
    cloud_function_id, app_id, user_id, original_trigger_type, original_trigger_config,
    reason, status, created_at, updated_at
)
SELECT cloud_fn.id, cloud_fn.app_id, cloud_fn.user_id,
    COALESCE(cloud_fn.trigger_type, ''), COALESCE(cloud_fn.trigger_config, ''),
    CASE WHEN TRIM(COALESCE(cloud_fn.trigger_type, '')) NOT IN ('', 'manual')
        THEN 'unsupported_trigger_type' ELSE 'unsupported_trigger_config' END,
    'pending', UTC_TIMESTAMP(), UTC_TIMESTAMP()
FROM cloud_functions AS cloud_fn
LEFT JOIN cloud_function_trigger_reconciliation_cases AS reconciliation
    ON reconciliation.cloud_function_id = cloud_fn.id
WHERE cloud_fn.deleted_at IS NULL
    AND reconciliation.cloud_function_id IS NULL
    AND (TRIM(COALESCE(cloud_fn.trigger_type, '')) NOT IN ('', 'manual')
        OR TRIM(COALESCE(cloud_fn.trigger_config, '')) <> '');

UPDATE cloud_functions
SET status = CASE
        WHEN TRIM(COALESCE(trigger_type, '')) NOT IN ('', 'manual')
            OR TRIM(COALESCE(trigger_config, '')) <> '' THEN 'inactive'
        ELSE status
    END,
    trigger_type = 'manual',
    trigger_config = '',
    updated_at = UTC_TIMESTAMP()
WHERE deleted_at IS NULL
    AND (TRIM(COALESCE(trigger_type, '')) NOT IN ('', 'manual')
        OR TRIM(COALESCE(trigger_config, '')) <> ''
        OR TRIM(COALESCE(trigger_type, '')) = '');
