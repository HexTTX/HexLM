-- User levels: the daily ledger of points, the days an identity was online, the payments that
-- earn points, the one-time trials of a higher edition, where each line's settlement got to and
-- when an identity's unbroken subscription began.
-- AutoMigrate may already have made all of it; each statement is a no-op or skipped then. MySQL
-- has no CREATE INDEX IF NOT EXISTS, so the table indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS level_ledgers (
    ledger_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    settle_day DATETIME(3) NOT NULL,
    earned BIGINT NOT NULL DEFAULT 0,
    normal_earned BIGINT NOT NULL DEFAULT 0,
    advanced_earned BIGINT NOT NULL DEFAULT 0,
    active_earned BIGINT NOT NULL DEFAULT 0,
    deducted BIGINT NOT NULL DEFAULT 0,
    balance BIGINT NOT NULL DEFAULT 0,
    level BIGINT NOT NULL DEFAULT 0,
    UNIQUE INDEX idx_level_ledgers_user_day (end_user_id, settle_day),
    INDEX idx_level_ledgers_app_day (app_id, settle_day)
);
CREATE TABLE IF NOT EXISTS active_days (
    end_user_id VARCHAR(36) NOT NULL,
    day DATETIME(3) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    PRIMARY KEY (end_user_id, day),
    INDEX idx_active_days_app_day (app_id, day)
);
CREATE TABLE IF NOT EXISTS level_credits (
    credit_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    purchase_id VARCHAR(36) NOT NULL,
    redeem_code_id VARCHAR(36),
    paid_minor BIGINT NOT NULL DEFAULT 0,
    renewal BOOLEAN NOT NULL DEFAULT FALSE,
    points BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL,
    settled_day DATETIME(3),
    revoked_at DATETIME(3),
    deducted_day DATETIME(3),
    INDEX idx_level_credits_user (end_user_id),
    INDEX idx_level_credits_purchase (purchase_id),
    INDEX idx_level_credits_app_created (app_id, created_at)
);
CREATE TABLE IF NOT EXISTS level_trials (
    trial_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    edition_id VARCHAR(36) NOT NULL,
    started_at DATETIME(3) NOT NULL,
    ends_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_level_trials_user_edition (end_user_id, edition_id)
);ALTER TABLE end_users ADD COLUMN senior_since DATETIME(3) NULL;
ALTER TABLE level_policies ADD COLUMN settled_through DATETIME(3) NULL;
