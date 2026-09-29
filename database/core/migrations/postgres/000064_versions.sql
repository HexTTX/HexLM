-- Replaces app_versions with versions: each version keeps a sealed key seed and its public key
-- string, is either active or revoked, and carries no uploaded file. No data is kept.
-- AutoMigrate may already have created versions; the CREATE statements are no-ops then.

DROP TABLE IF EXISTS app_versions;
CREATE TABLE IF NOT EXISTS versions (
    version_id VARCHAR(16) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    version_number VARCHAR(50) NOT NULL,
    public_key VARCHAR(128) NOT NULL,
    private_key TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    platform VARCHAR(16) NOT NULL DEFAULT 'all',
    version_code BIGINT NOT NULL,
    title VARCHAR(200) NOT NULL DEFAULT '',
    notes TEXT NOT NULL,
    download_url VARCHAR(500) NOT NULL DEFAULT '',
    digest VARCHAR(128) NOT NULL DEFAULT '',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    min_version VARCHAR(50) NOT NULL DEFAULT '',
    manifest BYTEA,
    manifest_sig BYTEA,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_versions_app_number ON versions(app_id, version_number);
CREATE INDEX IF NOT EXISTS idx_versions_app_code ON versions(app_id, version_code);
