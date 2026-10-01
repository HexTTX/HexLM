-- Risk evidence about identities, plus the enforcement index the step-down job scans by.
-- AutoMigrate may already have created them; the table is a no-op then and the index is skipped.
-- MySQL has no CREATE INDEX IF NOT EXISTS, so the table indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS risk_signals (
    signal_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    signal_type VARCHAR(32) NOT NULL,
    end_user_id VARCHAR(36),
    device_id VARCHAR(36),
    occurred_at DATETIME(3) NOT NULL,
    overturned_at DATETIME(3),
    reported_pin VARCHAR(128),
    INDEX idx_risk_signals_app_user (app_id, end_user_id, occurred_at),
    INDEX idx_risk_signals_occurred (occurred_at)
);
CREATE INDEX idx_enforcement_records_status_expires ON enforcement_records(status, expires_at);
