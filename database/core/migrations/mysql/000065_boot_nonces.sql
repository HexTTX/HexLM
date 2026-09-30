-- First authentication nonces: one row per passed first authentication, keyed by line and the
-- SHA-256 of the inner nonce; the replay check of first authentication reads it. AutoMigrate may
-- already have created it; the statement is a no-op then. MySQL has no CREATE INDEX IF NOT
-- EXISTS, so the index sits inside CREATE TABLE.

CREATE TABLE IF NOT EXISTS boot_nonces (
    app_id VARCHAR(36) NOT NULL,
    nonce_hash VARCHAR(64) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    PRIMARY KEY (app_id, nonce_hash),
    INDEX idx_boot_nonces_created (created_at)
);