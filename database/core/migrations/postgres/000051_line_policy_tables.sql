-- Per-line sign-up, store, user level and product line settings.
-- AutoMigrate may already have created them; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS signup_policies (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    signup_mode VARCHAR(16) NOT NULL DEFAULT 'scan',
    scan_issuers VARCHAR(64) NOT NULL DEFAULT 'wechat,qq',
    account_kinds VARCHAR(32) NOT NULL DEFAULT 'email,phone',
    idle_purge_days BIGINT NOT NULL DEFAULT 0,
    agreement_url VARCHAR(500) NOT NULL DEFAULT '',
    gift_start VARCHAR(10) NOT NULL DEFAULT '',
    gift_end VARCHAR(10) NOT NULL DEFAULT '',
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS store_policies (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    refund_window_hours BIGINT NOT NULL DEFAULT 24,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS level_policies (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    level_count BIGINT NOT NULL,
    strategy VARCHAR(16) NOT NULL DEFAULT 'gentle',
    telemetry_scoring BOOLEAN NOT NULL,
    normal_points BIGINT NOT NULL,
    normal_monthly_cap BIGINT NOT NULL,
    advanced_points BIGINT NOT NULL,
    advanced_monthly_cap BIGINT NOT NULL,
    yuan_per_point BIGINT NOT NULL,
    renewal_points BIGINT NOT NULL,
    seniority_months BIGINT NOT NULL,
    seniority_points BIGINT NOT NULL,
    points_cap BIGINT NOT NULL,
    daily_active_points BIGINT NOT NULL,
    weekly_active_points BIGINT NOT NULL,
    active_monthly_cap BIGINT NOT NULL,
    lapse_reset_days BIGINT NOT NULL,
    hold_days BIGINT NOT NULL,
    idle_decay_days BIGINT NOT NULL,
    idle_decay_percent BIGINT NOT NULL,
    main_discount_level BIGINT NOT NULL,
    main_discount_rate BIGINT NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS edition_bases (
    app_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    feat_codes VARCHAR(700) NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS editions (
    edition_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    edition_rank BIGINT NOT NULL,
    code VARCHAR(32) NOT NULL,
    name VARCHAR(50) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    device_bonus BIGINT NOT NULL,
    session_bonus BIGINT NOT NULL,
    rebind_bonus BIGINT NOT NULL,
    feat_codes VARCHAR(700) NOT NULL,
    discount_level BIGINT NOT NULL,
    discount_rate BIGINT NOT NULL,
    upgrade_level BIGINT NOT NULL,
    upgrade_rate BIGINT NOT NULL,
    trial_level BIGINT NOT NULL,
    trial_days BIGINT NOT NULL,
    beta_min_level BIGINT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_editions_app_code ON editions(app_id, code);
CREATE UNIQUE INDEX IF NOT EXISTS idx_editions_app_rank ON editions(app_id, edition_rank);
