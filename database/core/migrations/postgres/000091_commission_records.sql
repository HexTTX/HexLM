-- Commission records: what each agent on a selling chain earns on an order, from accrual through
-- the guard period to the payout that settles it, with clawbacks as negative rows.
-- AutoMigrate may already have made the table and its indexes; each statement is a no-op then.
CREATE TABLE IF NOT EXISTS commission_records (
    commission_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    purchase_id VARCHAR(18) NOT NULL,
    agent_id VARCHAR(36) NOT NULL,
    tier VARCHAR(16) NOT NULL,
    amount_minor BIGINT NOT NULL,
    status VARCHAR(16) NOT NULL,
    accrued_at TIMESTAMP WITH TIME ZONE NOT NULL,
    settled_at TIMESTAMP WITH TIME ZONE,
    settled_by VARCHAR(36) NOT NULL DEFAULT '',
    payout_ref VARCHAR(64) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_commission_records_app_accrued ON commission_records(app_id, accrued_at);
CREATE INDEX IF NOT EXISTS idx_commission_records_purchase ON commission_records(purchase_id);
CREATE INDEX IF NOT EXISTS idx_commission_records_agent_status ON commission_records(agent_id, status);
CREATE INDEX IF NOT EXISTS idx_commission_records_status_accrued ON commission_records(status, accrued_at);
CREATE INDEX IF NOT EXISTS idx_commission_records_payout_ref ON commission_records(payout_ref);
