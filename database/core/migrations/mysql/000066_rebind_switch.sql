-- The last free device switch of an entitlement, which the switch interval counts from, and the
-- time deductions of device switches paid from a time balance. AutoMigrate may already have
-- created them; the column is skipped when it exists and the table is a no-op. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.

ALTER TABLE entitlements ADD COLUMN rebind_last_at DATETIME(3) NULL;
CREATE TABLE IF NOT EXISTS time_spends (
    spend_id VARCHAR(36) PRIMARY KEY,
    end_user_id VARCHAR(36),
    app_id VARCHAR(36) NOT NULL,
    op_id VARCHAR(64) NOT NULL,
    seconds BIGINT NOT NULL,
    reason VARCHAR(16) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_time_spends_op (end_user_id, app_id, op_id)
);