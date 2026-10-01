-- Enterprises on a line, the machines on their seat lists, and the trail of the seat gate.
-- AutoMigrate may already have created them; every statement is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS organizations (
    organization_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    name VARCHAR(64) NOT NULL,
    seat_cap INT NOT NULL,
    member_mode VARCHAR(16) NOT NULL,
    status VARCHAR(16) NOT NULL,
    expires_at DATETIME(3),
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_organizations_app_name (app_id, name)
);
CREATE TABLE IF NOT EXISTS seat_grants (
    grant_id VARCHAR(36) PRIMARY KEY,
    organization_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    granted_by VARCHAR(36) NOT NULL,
    chain_id VARCHAR(36),
    end_user_id VARCHAR(36),
    granted_at DATETIME(3) NOT NULL,
    revoked_at DATETIME(3),
    INDEX idx_seat_grants_org (organization_id, revoked_at),
    INDEX idx_seat_grants_app (app_id),
    INDEX idx_seat_grants_chain (chain_id)
);
CREATE TABLE IF NOT EXISTS seat_logs (
    seat_log_id VARCHAR(36) PRIMARY KEY,
    organization_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    outcome VARCHAR(16) NOT NULL,
    repeat_count BIGINT NOT NULL,
    occurred_at DATETIME(3) NOT NULL,
    last_at DATETIME(3),
    chain_id VARCHAR(36),
    end_user_id VARCHAR(36),
    INDEX idx_seat_logs_org (organization_id, occurred_at),
    INDEX idx_seat_logs_app (app_id),
    INDEX idx_seat_logs_last (last_at),
    INDEX idx_seat_logs_chain (chain_id)
);
