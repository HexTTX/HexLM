-- Per-line sign-up, store, user level and product line settings.
-- AutoMigrate may already have created them; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS signup_policies (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    signup_mode VARCHAR(16) NOT NULL DEFAULT 'scan',
    scan_issuers VARCHAR(64) NOT NULL DEFAULT 'wechat,qq',
    account_kinds VARCHAR(32) NOT NULL DEFAULT 'email,phone',
    idle_purge_days INTEGER NOT NULL DEFAULT 0,
    agreement_url VARCHAR(500) NOT NULL DEFAULT '',
    gift_start VARCHAR(10) NOT NULL DEFAULT '',
    gift_end VARCHAR(10) NOT NULL DEFAULT '',
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS store_policies (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    refund_window_hours INTEGER NOT NULL DEFAULT 24,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS level_policies (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    level_count INTEGER NOT NULL,
    strategy VARCHAR(16) NOT NULL DEFAULT 'gentle',
    telemetry_scoring BOOLEAN NOT NULL,
    normal_points INTEGER NOT NULL,
    normal_monthly_cap INTEGER NOT NULL,
    advanced_points INTEGER NOT NULL,
    advanced_monthly_cap INTEGER NOT NULL,
    yuan_per_point INTEGER NOT NULL,
    renewal_points INTEGER NOT NULL,
    seniority_months INTEGER NOT NULL,
    seniority_points INTEGER NOT NULL,
    points_cap INTEGER NOT NULL,
    daily_active_points INTEGER NOT NULL,
    weekly_active_points INTEGER NOT NULL,
    active_monthly_cap INTEGER NOT NULL,
    lapse_reset_days INTEGER NOT NULL,
    hold_days INTEGER NOT NULL,
    idle_decay_days INTEGER NOT NULL,
    idle_decay_percent INTEGER NOT NULL,
    main_discount_level INTEGER NOT NULL,
    main_discount_rate INTEGER NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS edition_bases (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at DATETIME,
    updated_at DATETIME,
    feat_codes VARCHAR(700) NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS editions (
    edition_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    created_at DATETIME,
    updated_at DATETIME,
    edition_rank INTEGER NOT NULL,
    code VARCHAR(32) NOT NULL,
    name VARCHAR(50) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    device_bonus INTEGER NOT NULL,
    session_bonus INTEGER NOT NULL,
    rebind_bonus INTEGER NOT NULL,
    feat_codes VARCHAR(700) NOT NULL,
    discount_level INTEGER NOT NULL,
    discount_rate INTEGER NOT NULL,
    upgrade_level INTEGER NOT NULL,
    upgrade_rate INTEGER NOT NULL,
    trial_level INTEGER NOT NULL,
    trial_days INTEGER NOT NULL,
    beta_min_level INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_editions_app_code ON editions(app_id, code);
CREATE UNIQUE INDEX IF NOT EXISTS idx_editions_app_rank ON editions(app_id, edition_rank);
