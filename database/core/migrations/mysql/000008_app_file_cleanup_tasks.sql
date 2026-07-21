CREATE TABLE IF NOT EXISTS app_file_cleanup_tasks (
    id VARCHAR(36) PRIMARY KEY,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    resource_type VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    attempt_count INT NOT NULL DEFAULT 0,
    next_attempt_at DATETIME(6) NOT NULL,
    processing_started_at DATETIME(6) NULL,
    last_error TEXT NOT NULL,
    completed_at DATETIME(6) NULL
);

CREATE UNIQUE INDEX idx_app_file_cleanup_tasks_app_resource
ON app_file_cleanup_tasks(app_id, resource_type);

CREATE INDEX idx_app_file_cleanup_tasks_due
ON app_file_cleanup_tasks(status, next_attempt_at);
