-- Verification codes for account sign-up and password recovery, and the log of code requests the
-- daily cap counts and owners read. AutoMigrate may already have created them; every statement is
-- a no-op then. MySQL has no CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.

CREATE TABLE IF NOT EXISTS verify_codes (
    verify_code_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    purpose VARCHAR(16) NOT NULL,
    contact_kind VARCHAR(8) NOT NULL,
    contact_digest VARCHAR(64) NOT NULL,
    code_hash VARCHAR(64) NOT NULL,
    attempts BIGINT NOT NULL,
    expires_at DATETIME(3) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    used_at DATETIME(3) NULL,
    INDEX idx_verify_codes_lookup (app_id, purpose, contact_digest, created_at),
    INDEX idx_verify_codes_created (created_at)
);
CREATE TABLE IF NOT EXISTS code_send_logs (
    log_id VARCHAR(36) PRIMARY KEY,
    tenant_account_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    purpose VARCHAR(16) NOT NULL,
    channel VARCHAR(8) NOT NULL,
    result VARCHAR(16) NOT NULL,
    contact_masked VARCHAR(128) NOT NULL,
    contact_digest VARCHAR(64) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    sender_config_id VARCHAR(36) NULL,
    reason VARCHAR(255) NOT NULL DEFAULT '',
    sent_at DATETIME(3) NULL,
    INDEX idx_code_send_logs_owner_contact (tenant_account_id, contact_digest, created_at),
    INDEX idx_code_send_logs_owner_created (tenant_account_id, created_at),
    INDEX idx_code_send_logs_created (created_at)
);
