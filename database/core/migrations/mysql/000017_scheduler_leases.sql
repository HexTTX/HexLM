CREATE TABLE IF NOT EXISTS scheduler_leases (
    task_name VARCHAR(64) PRIMARY KEY,
    owner_id VARCHAR(64) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    INDEX idx_scheduler_leases_expires_at (expires_at)
);
