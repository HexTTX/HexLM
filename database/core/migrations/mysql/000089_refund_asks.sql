-- Refund asks: one row per request to give a purchase's money back, with where it came from, the
-- owner's answer, the refund number sent to the channel and how far following it up has gone.
-- AutoMigrate may already have made the table; the CREATE is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS refund_asks (
    ask_id VARCHAR(18) PRIMARY KEY,
    display_code VARCHAR(8) NOT NULL,
    purchase_id VARCHAR(18) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    origin VARCHAR(16) NOT NULL,
    reason VARCHAR(800) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL,
    submitted_at DATETIME(3) NOT NULL,
    created_by VARCHAR(36) NOT NULL DEFAULT '',
    pay_case_id VARCHAR(36),
    reviewed_by VARCHAR(36) NOT NULL DEFAULT '',
    reviewed_at DATETIME(3),
    verdict VARCHAR(800) NOT NULL DEFAULT '',
    out_refund_no VARCHAR(24),
    platform_refund_id VARCHAR(64) NOT NULL DEFAULT '',
    fail_reason VARCHAR(800) NOT NULL DEFAULT '',
    attempts INT NOT NULL DEFAULT 0,
    next_attempt_at DATETIME(3),
    resolved_at DATETIME(3),
    reclaimed_at DATETIME(3),
    INDEX idx_refund_asks_app_display (app_id, display_code),
    INDEX idx_refund_asks_purchase (purchase_id),
    INDEX idx_refund_asks_status_submitted (status, submitted_at),
    INDEX idx_refund_asks_pay_case (pay_case_id),
    UNIQUE INDEX idx_refund_asks_out_refund_no (out_refund_no),
    INDEX idx_refund_asks_next_attempt (next_attempt_at)
);
