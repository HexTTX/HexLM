CREATE TABLE IF NOT EXISTS cloud_function_trigger_reconciliation_cases (
    cloud_function_id TEXT PRIMARY KEY,
    app_id TEXT NOT NULL,
    user_id TEXT NOT NULL,
    original_trigger_type TEXT NOT NULL,
    original_trigger_config TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

INSERT INTO cloud_function_trigger_reconciliation_cases (
    cloud_function_id, app_id, user_id, original_trigger_type, original_trigger_config,
    reason, status, created_at, updated_at
)
SELECT function.id, function.app_id, function.user_id,
    COALESCE(function.trigger_type, ''), COALESCE(function.trigger_config, ''),
    CASE WHEN trim(COALESCE(function.trigger_type, '')) NOT IN ('', 'manual')
        THEN 'unsupported_trigger_type' ELSE 'unsupported_trigger_config' END,
    'pending', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
FROM cloud_functions AS function
LEFT JOIN cloud_function_trigger_reconciliation_cases AS reconciliation
    ON reconciliation.cloud_function_id = function.id
WHERE function.deleted_at IS NULL
    AND reconciliation.cloud_function_id IS NULL
    AND (trim(COALESCE(function.trigger_type, '')) NOT IN ('', 'manual')
        OR trim(COALESCE(function.trigger_config, '')) <> '');

UPDATE cloud_functions
SET status = CASE
        WHEN trim(COALESCE(trigger_type, '')) NOT IN ('', 'manual')
            OR trim(COALESCE(trigger_config, '')) <> '' THEN 'inactive'
        ELSE status
    END,
    trigger_type = 'manual',
    trigger_config = '',
    updated_at = CURRENT_TIMESTAMP
WHERE deleted_at IS NULL
    AND (trim(COALESCE(trigger_type, '')) NOT IN ('', 'manual')
        OR trim(COALESCE(trigger_config, '')) <> ''
        OR trim(COALESCE(trigger_type, '')) = '');
