-- Cloud functions trade temporary vendor credentials instead of running owner code on the platform:
-- the old sandbox's functions and its trigger reconciliation table go, with no data to carry over,
-- and each line gets one cloud vendor account with its functions under it. MySQL has no CREATE
-- INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
DROP TABLE IF EXISTS cloud_function_trigger_reconciliation_cases;
DROP TABLE IF EXISTS cloud_functions;
CREATE TABLE IF NOT EXISTS func_accounts (
    app_id VARCHAR(36) PRIMARY KEY,
    provider VARCHAR(16) NOT NULL,
    key_id VARCHAR(128) NOT NULL,
    vendor_key TEXT NOT NULL,
    role_arn VARCHAR(255) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS func_credentials (
    id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    function_id VARCHAR(64) NOT NULL,
    region VARCHAR(32) NOT NULL,
    function_name VARCHAR(128) NOT NULL,
    required_feat VARCHAR(64) NOT NULL DEFAULT '',
    last_failure VARCHAR(512) NOT NULL DEFAULT '',
    last_failed_at DATETIME(3),
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_func_credentials_app_function (app_id, function_id)
);