CREATE TABLE IF NOT EXISTS scheduler_leases (
    task_name VARCHAR(64) PRIMARY KEY,
    owner_id VARCHAR(64) NOT NULL,
    expires_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

DROP INDEX IF EXISTS idx_scheduler_leases_expires_at;

CREATE TABLE scheduler_leases_rebuilt (
    task_name VARCHAR(64) PRIMARY KEY,
    owner_id VARCHAR(64) NOT NULL,
    expires_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

INSERT INTO scheduler_leases_rebuilt (task_name, owner_id, expires_at, updated_at)
SELECT task_name,
       owner_id,
       COALESCE(expires_at, '1970-01-01 00:00:00'),
       COALESCE(updated_at, '1970-01-01 00:00:00')
FROM scheduler_leases;

DROP TABLE scheduler_leases;
ALTER TABLE scheduler_leases_rebuilt RENAME TO scheduler_leases;
CREATE INDEX idx_scheduler_leases_expires_at ON scheduler_leases(expires_at);
