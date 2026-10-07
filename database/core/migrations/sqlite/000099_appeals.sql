-- Appeals: one per over-quota enforcement, with what it was judged on and who took each step.
-- AutoMigrate may already have made it; each statement is a no-op then.
CREATE TABLE IF NOT EXISTS appeals (
    appeal_id VARCHAR(18) PRIMARY KEY,
    display_code VARCHAR(8) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36),
    record_id VARCHAR(36) NOT NULL,
    reason VARCHAR(2000) NOT NULL,
    submitted_at DATETIME NOT NULL,
    signal_snapshot TEXT NOT NULL,
    score_then INTEGER NOT NULL DEFAULT 0,
    accepted_at DATETIME,
    accepted_by VARCHAR(36) NOT NULL DEFAULT '',
    verdict VARCHAR(16) NOT NULL DEFAULT '',
    resolved_at DATETIME,
    resolved_by VARCHAR(36) NOT NULL DEFAULT '',
    replied_at DATETIME,
    replied_by VARCHAR(36) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_appeals_record ON appeals(record_id);
CREATE INDEX IF NOT EXISTS idx_appeals_app_display ON appeals(app_id, display_code);
CREATE INDEX IF NOT EXISTS idx_appeals_app_submitted ON appeals(app_id, submitted_at);
CREATE INDEX IF NOT EXISTS idx_appeals_end_user ON appeals(end_user_id);
