-- Verification codes for account sign-up and password recovery, and the log of code requests the
-- daily cap counts and owners read. AutoMigrate may already have created them; every statement is
-- a no-op then.

CREATE TABLE IF NOT EXISTS verify_codes (
    verify_code_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    purpose VARCHAR(16) NOT NULL,
    contact_kind VARCHAR(8) NOT NULL,
    contact_digest VARCHAR(64) NOT NULL,
    code_hash VARCHAR(64) NOT NULL,
    attempts BIGINT NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    used_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_verify_codes_lookup ON verify_codes(app_id, purpose, contact_digest, created_at);
CREATE INDEX IF NOT EXISTS idx_verify_codes_created ON verify_codes(created_at);
CREATE TABLE IF NOT EXISTS code_send_logs (
    log_id VARCHAR(36) PRIMARY KEY,
    tenant_account_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    purpose VARCHAR(16) NOT NULL,
    channel VARCHAR(8) NOT NULL,
    result VARCHAR(16) NOT NULL,
    contact_masked VARCHAR(128) NOT NULL,
    contact_digest VARCHAR(64) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    sender_config_id VARCHAR(36),
    reason VARCHAR(255) NOT NULL DEFAULT '',
    sent_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_code_send_logs_owner_contact ON code_send_logs(tenant_account_id, contact_digest, created_at);
CREATE INDEX IF NOT EXISTS idx_code_send_logs_owner_created ON code_send_logs(tenant_account_id, created_at);
CREATE INDEX IF NOT EXISTS idx_code_send_logs_created ON code_send_logs(created_at);
