-- Devices, keyed by a peppered hash of the identifier a terminal reports, and device chains:
-- the reissue key one identity holds on one device. AutoMigrate may already have created them;
-- the statements are no-ops then. MySQL has no CREATE INDEX IF NOT EXISTS, so the indexes sit
-- inside CREATE TABLE.

CREATE TABLE IF NOT EXISTS devices (
    device_id VARCHAR(36) PRIMARY KEY,
    fingerprint_hash VARCHAR(64) NOT NULL,
    first_seen_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_devices_fingerprint (fingerprint_hash)
);
CREATE TABLE IF NOT EXISTS reissue_credentials (
    chain_id VARCHAR(36) PRIMARY KEY,
    end_user_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    device_id VARCHAR(36) NOT NULL,
    reissue_key_id VARCHAR(36) NOT NULL,
    reissue_key TEXT NOT NULL,
    generation BIGINT NOT NULL DEFAULT 1,
    created_at DATETIME(3) NOT NULL,
    expires_at DATETIME(3) NOT NULL,
    revoked_at DATETIME(3) NULL,
    UNIQUE INDEX idx_reissue_credentials_key (reissue_key_id),
    INDEX idx_reissue_credentials_user_device (end_user_id, device_id),
    INDEX idx_reissue_credentials_app (app_id)
);
