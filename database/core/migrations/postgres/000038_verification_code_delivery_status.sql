ALTER TABLE verification_codes ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'success';
ALTER TABLE verification_codes ADD COLUMN delivery_error TEXT;

CREATE TABLE IF NOT EXISTS verification_code_delivery_locks (
    app_id VARCHAR(36) NOT NULL,
    type VARCHAR(20) NOT NULL,
    target VARCHAR(100) NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE,
    PRIMARY KEY (app_id, type, target)
);
