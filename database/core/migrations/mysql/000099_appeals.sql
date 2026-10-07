-- Appeals: one per over-quota enforcement, with what it was judged on and who took each step.
-- AutoMigrate may already have made it; each statement is a no-op then. MySQL
-- has no CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS appeals (
    appeal_id VARCHAR(18) PRIMARY KEY,
    display_code VARCHAR(8) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36),
    record_id VARCHAR(36) NOT NULL,
    reason VARCHAR(2000) NOT NULL,
    submitted_at DATETIME(3) NOT NULL,
    signal_snapshot TEXT NOT NULL,
    score_then BIGINT NOT NULL DEFAULT 0,
    accepted_at DATETIME(3),
    accepted_by VARCHAR(36) NOT NULL DEFAULT '',
    verdict VARCHAR(16) NOT NULL DEFAULT '',
    resolved_at DATETIME(3),
    resolved_by VARCHAR(36) NOT NULL DEFAULT '',
    replied_at DATETIME(3),
    replied_by VARCHAR(36) NOT NULL DEFAULT '',
    UNIQUE INDEX idx_appeals_record (record_id),
    INDEX idx_appeals_app_display (app_id, display_code),
    INDEX idx_appeals_app_submitted (app_id, submitted_at),
    INDEX idx_appeals_end_user (end_user_id)
);
