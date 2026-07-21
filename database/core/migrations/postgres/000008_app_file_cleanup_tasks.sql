CREATE TABLE IF NOT EXISTS app_file_cleanup_tasks (
    id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    resource_type VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMP WITH TIME ZONE NOT NULL,
    processing_started_at TIMESTAMP WITH TIME ZONE NULL,
    last_error TEXT NOT NULL DEFAULT '',
    completed_at TIMESTAMP WITH TIME ZONE NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_app_file_cleanup_tasks_app_resource
ON app_file_cleanup_tasks(app_id, resource_type);

CREATE INDEX IF NOT EXISTS idx_app_file_cleanup_tasks_due
ON app_file_cleanup_tasks(status, next_attempt_at);
