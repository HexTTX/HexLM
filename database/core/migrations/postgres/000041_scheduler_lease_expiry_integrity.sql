CREATE TABLE IF NOT EXISTS scheduler_leases (
    task_name VARCHAR(64) PRIMARY KEY,
    owner_id VARCHAR(64) NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_scheduler_leases_expires_at ON scheduler_leases(expires_at);

UPDATE scheduler_leases
SET expires_at = TIMESTAMPTZ '1970-01-01 00:00:00+00'
WHERE expires_at IS NULL;

ALTER TABLE scheduler_leases
ALTER COLUMN expires_at SET NOT NULL;
