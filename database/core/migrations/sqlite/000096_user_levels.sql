-- User levels: the daily ledger of points, the days an identity was online, the payments that
-- earn points, the one-time trials of a higher edition, where each line's settlement got to and
-- when an identity's unbroken subscription began.
-- AutoMigrate may already have made all of it; each statement is a no-op or skipped then.
CREATE TABLE IF NOT EXISTS level_ledgers (
    ledger_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    settle_day DATETIME NOT NULL,
    earned INTEGER NOT NULL DEFAULT 0,
    normal_earned INTEGER NOT NULL DEFAULT 0,
    advanced_earned INTEGER NOT NULL DEFAULT 0,
    active_earned INTEGER NOT NULL DEFAULT 0,
    deducted INTEGER NOT NULL DEFAULT 0,
    balance INTEGER NOT NULL DEFAULT 0,
    level INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS active_days (
    end_user_id VARCHAR(36) NOT NULL,
    day DATETIME NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    PRIMARY KEY (end_user_id, day)
);
CREATE TABLE IF NOT EXISTS level_credits (
    credit_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    purchase_id VARCHAR(36) NOT NULL,
    redeem_code_id VARCHAR(36),
    paid_minor INTEGER NOT NULL DEFAULT 0,
    renewal NUMERIC NOT NULL DEFAULT FALSE,
    points INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL,
    settled_day DATETIME,
    revoked_at DATETIME,
    deducted_day DATETIME
);
CREATE TABLE IF NOT EXISTS level_trials (
    trial_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    edition_id VARCHAR(36) NOT NULL,
    started_at DATETIME NOT NULL,
    ends_at DATETIME NOT NULL
);CREATE UNIQUE INDEX IF NOT EXISTS idx_level_ledgers_user_day ON level_ledgers(end_user_id, settle_day);
CREATE INDEX IF NOT EXISTS idx_level_ledgers_app_day ON level_ledgers(app_id, settle_day);
CREATE INDEX IF NOT EXISTS idx_active_days_app_day ON active_days(app_id, day);
CREATE INDEX IF NOT EXISTS idx_level_credits_user ON level_credits(end_user_id);
CREATE INDEX IF NOT EXISTS idx_level_credits_purchase ON level_credits(purchase_id);
CREATE INDEX IF NOT EXISTS idx_level_credits_app_created ON level_credits(app_id, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_level_trials_user_edition ON level_trials(end_user_id, edition_id);ALTER TABLE end_users ADD COLUMN senior_since DATETIME;
ALTER TABLE level_policies ADD COLUMN settled_through DATETIME;
