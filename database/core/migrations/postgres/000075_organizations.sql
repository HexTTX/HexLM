-- Enterprises on a line, the machines on their seat lists, and the trail of the seat gate.
-- AutoMigrate may already have created them; every statement is a no-op then.
CREATE TABLE IF NOT EXISTS organizations (
    organization_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    name VARCHAR(64) NOT NULL,
    seat_cap INTEGER NOT NULL,
    member_mode VARCHAR(16) NOT NULL,
    status VARCHAR(16) NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_organizations_app_name ON organizations(app_id, name);
CREATE TABLE IF NOT EXISTS seat_grants (
    grant_id VARCHAR(36) PRIMARY KEY,
    organization_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    granted_by VARCHAR(36) NOT NULL,
    chain_id VARCHAR(36),
    end_user_id VARCHAR(36),
    granted_at TIMESTAMP WITH TIME ZONE NOT NULL,
    revoked_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_seat_grants_org ON seat_grants(organization_id, revoked_at);
CREATE INDEX IF NOT EXISTS idx_seat_grants_app ON seat_grants(app_id);
CREATE INDEX IF NOT EXISTS idx_seat_grants_chain ON seat_grants(chain_id);
CREATE TABLE IF NOT EXISTS seat_logs (
    seat_log_id VARCHAR(36) PRIMARY KEY,
    organization_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    outcome VARCHAR(16) NOT NULL,
    repeat_count BIGINT NOT NULL,
    occurred_at TIMESTAMP WITH TIME ZONE NOT NULL,
    last_at TIMESTAMP WITH TIME ZONE,
    chain_id VARCHAR(36),
    end_user_id VARCHAR(36)
);
CREATE INDEX IF NOT EXISTS idx_seat_logs_org ON seat_logs(organization_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_seat_logs_app ON seat_logs(app_id);
CREATE INDEX IF NOT EXISTS idx_seat_logs_last ON seat_logs(last_at);
CREATE INDEX IF NOT EXISTS idx_seat_logs_chain ON seat_logs(chain_id);
