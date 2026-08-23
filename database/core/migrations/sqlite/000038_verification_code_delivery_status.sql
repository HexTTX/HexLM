ALTER TABLE verification_codes ADD COLUMN status TEXT NOT NULL DEFAULT 'success';
ALTER TABLE verification_codes ADD COLUMN delivery_error TEXT;

CREATE TABLE IF NOT EXISTS verification_code_delivery_locks (
    app_id TEXT NOT NULL,
    type TEXT NOT NULL,
    target TEXT NOT NULL,
    updated_at DATETIME,
    PRIMARY KEY (app_id, type, target)
);
