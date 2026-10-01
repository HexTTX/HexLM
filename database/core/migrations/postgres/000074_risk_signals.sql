-- Risk evidence about identities, plus the enforcement index the step-down job scans by.
-- AutoMigrate may already have created them; the table is a no-op then and the index is skipped.
CREATE TABLE IF NOT EXISTS risk_signals (
    signal_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    signal_type VARCHAR(32) NOT NULL,
    end_user_id VARCHAR(36),
    device_id VARCHAR(36),
    occurred_at TIMESTAMP WITH TIME ZONE NOT NULL,
    overturned_at TIMESTAMP WITH TIME ZONE,
    reported_pin VARCHAR(128)
);
CREATE INDEX IF NOT EXISTS idx_risk_signals_app_user ON risk_signals(app_id, end_user_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_risk_signals_occurred ON risk_signals(occurred_at);
CREATE INDEX idx_enforcement_records_status_expires ON enforcement_records(status, expires_at);
