ALTER TABLE verification_codes ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'success';
ALTER TABLE verification_codes ADD COLUMN delivery_error TEXT NULL;

CREATE TABLE IF NOT EXISTS verification_code_delivery_locks (
    app_id VARCHAR(36) NOT NULL,
    type VARCHAR(20) NOT NULL,
    target VARCHAR(100) NOT NULL,
    updated_at DATETIME(6) NULL,
    PRIMARY KEY (app_id, type, target)
);
