-- Refund asks: one row per request to give a purchase's money back, with where it came from, the
-- owner's answer, the refund number sent to the channel and how far following it up has gone.
-- AutoMigrate may already have made the table and its indexes; each statement is a no-op then.
CREATE TABLE IF NOT EXISTS refund_asks (
    ask_id VARCHAR(18) PRIMARY KEY,
    display_code VARCHAR(8) NOT NULL,
    purchase_id VARCHAR(18) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    origin VARCHAR(16) NOT NULL,
    reason VARCHAR(800) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL,
    submitted_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_by VARCHAR(36) NOT NULL DEFAULT '',
    pay_case_id VARCHAR(36),
    reviewed_by VARCHAR(36) NOT NULL DEFAULT '',
    reviewed_at TIMESTAMP WITH TIME ZONE,
    verdict VARCHAR(800) NOT NULL DEFAULT '',
    out_refund_no VARCHAR(24),
    platform_refund_id VARCHAR(64) NOT NULL DEFAULT '',
    fail_reason VARCHAR(800) NOT NULL DEFAULT '',
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMP WITH TIME ZONE,
    resolved_at TIMESTAMP WITH TIME ZONE,
    reclaimed_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_refund_asks_app_display ON refund_asks(app_id, display_code);
CREATE INDEX IF NOT EXISTS idx_refund_asks_purchase ON refund_asks(purchase_id);
CREATE INDEX IF NOT EXISTS idx_refund_asks_status_submitted ON refund_asks(status, submitted_at);
CREATE INDEX IF NOT EXISTS idx_refund_asks_pay_case ON refund_asks(pay_case_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_refund_asks_out_refund_no ON refund_asks(out_refund_no);
CREATE INDEX IF NOT EXISTS idx_refund_asks_next_attempt ON refund_asks(next_attempt_at);
