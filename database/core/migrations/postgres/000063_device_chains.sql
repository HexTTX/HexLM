-- Devices, keyed by a peppered hash of the identifier a terminal reports, and device chains:
-- the reissue key one identity holds on one device. AutoMigrate may already have created them;
-- every statement is a no-op then.

CREATE TABLE IF NOT EXISTS devices (
    device_id VARCHAR(36) PRIMARY KEY,
    fingerprint_hash VARCHAR(64) NOT NULL,
    first_seen_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_devices_fingerprint ON devices(fingerprint_hash);
CREATE TABLE IF NOT EXISTS reissue_credentials (
    chain_id VARCHAR(36) PRIMARY KEY,
    end_user_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    device_id VARCHAR(36) NOT NULL,
    reissue_key_id VARCHAR(36) NOT NULL,
    reissue_key TEXT NOT NULL,
    generation BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    revoked_at TIMESTAMP WITH TIME ZONE
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_reissue_credentials_key ON reissue_credentials(reissue_key_id);
CREATE INDEX IF NOT EXISTS idx_reissue_credentials_user_device ON reissue_credentials(end_user_id, device_id);
CREATE INDEX IF NOT EXISTS idx_reissue_credentials_app ON reissue_credentials(app_id);
