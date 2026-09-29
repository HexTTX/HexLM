-- Replaces app_versions with versions: each version keeps a sealed key seed and its public key
-- string, is either active or revoked, and carries no uploaded file. No data is kept.
-- AutoMigrate may already have created versions; the CREATE statement is a no-op then. MySQL has
-- no CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.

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
    manifest LONGBLOB NULL,
    manifest_sig LONGBLOB NULL,
    created_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_versions_app_number (app_id, version_number),
    INDEX idx_versions_app_code (app_id, version_code)
);
