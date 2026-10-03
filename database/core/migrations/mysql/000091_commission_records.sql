-- Commission records: what each agent on a selling chain earns on an order, from accrual through
-- the guard period to the payout that settles it, with clawbacks as negative rows.
-- AutoMigrate may already have made the table; the CREATE is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS commission_records (
    commission_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    purchase_id VARCHAR(18) NOT NULL,
    agent_id VARCHAR(36) NOT NULL,
    tier VARCHAR(16) NOT NULL,
    amount_minor BIGINT NOT NULL,
    status VARCHAR(16) NOT NULL,
    accrued_at DATETIME(3) NOT NULL,
    settled_at DATETIME(3),
    settled_by VARCHAR(36) NOT NULL DEFAULT '',
    payout_ref VARCHAR(64) NOT NULL DEFAULT '',
    INDEX idx_commission_records_app_accrued (app_id, accrued_at),
    INDEX idx_commission_records_purchase (purchase_id),
    INDEX idx_commission_records_agent_status (agent_id, status),
    INDEX idx_commission_records_status_accrued (status, accrued_at),
    INDEX idx_commission_records_payout_ref (payout_ref)
);
