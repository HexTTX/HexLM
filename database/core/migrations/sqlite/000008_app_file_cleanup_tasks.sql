CREATE TABLE IF NOT EXISTS app_file_cleanup_tasks (
    id TEXT PRIMARY KEY,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    resource_type VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at DATETIME NOT NULL,
    processing_started_at DATETIME,
    last_error TEXT NOT NULL DEFAULT '',
    completed_at DATETIME
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_app_file_cleanup_tasks_app_resource
ON app_file_cleanup_tasks(app_id, resource_type);

CREATE INDEX IF NOT EXISTS idx_app_file_cleanup_tasks_due
ON app_file_cleanup_tasks(status, next_attempt_at);
