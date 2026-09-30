-- First authentication nonces: one row per passed first authentication, keyed by line and the
-- SHA-256 of the inner nonce; the replay check of first authentication reads it. AutoMigrate may
-- already have created it; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS boot_nonces (
    app_id VARCHAR(36) NOT NULL,
    nonce_hash VARCHAR(64) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (app_id, nonce_hash)
);
CREATE INDEX IF NOT EXISTS idx_boot_nonces_created ON boot_nonces(created_at);