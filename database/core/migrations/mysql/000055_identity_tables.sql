-- End-user identities, credentials, entitlements, enforcement records, issued cards and coin spends.
-- AutoMigrate may already have created them; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS end_users (
    end_user_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    mode VARCHAR(16) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    promo_opt_out BOOLEAN NOT NULL,
    level_points BIGINT NOT NULL,
    level BIGINT NOT NULL,
    level_held_until DATETIME(3),
    last_seen_at DATETIME(3),
    INDEX idx_end_users_app (app_id)
);

CREATE TABLE IF NOT EXISTS credentials (
    credential_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    user_name VARCHAR(64),
    password_hash VARCHAR(255),
    card_number VARCHAR(64),
    dog_id VARCHAR(255),
    device_id VARCHAR(128),
    organization_id VARCHAR(36),
    email TEXT,
    email_digest VARCHAR(64),
    phone TEXT,
    phone_digest VARCHAR(64),
    contact_verified_at DATETIME(3),
    UNIQUE INDEX idx_credentials_end_user (end_user_id),
    UNIQUE INDEX idx_credentials_app_user_name (app_id, user_name),
    UNIQUE INDEX idx_credentials_app_card (app_id, card_number),
    UNIQUE INDEX idx_credentials_app_dog (app_id, dog_id),
    UNIQUE INDEX idx_credentials_app_email (app_id, email_digest),
    UNIQUE INDEX idx_credentials_app_phone (app_id, phone_digest),
    INDEX idx_credentials_organization (organization_id)
);

CREATE TABLE IF NOT EXISTS entitlements (
    entitlement_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    expires_at DATETIME(3),
    active_tier VARCHAR(16) NOT NULL,
    coin_balance BIGINT NOT NULL,
    feat_codes VARCHAR(700) NOT NULL,
    freeze_until DATETIME(3),
    active_edition_id VARCHAR(36),
    rebind_free_used BIGINT NOT NULL,
    rebind_period_start DATETIME(3),
    trial_grant BOOLEAN NOT NULL,
    revision BIGINT NOT NULL,
    INDEX idx_entitlements_app (app_id),
    UNIQUE INDEX idx_entitlements_end_user (end_user_id)
);

CREATE TABLE IF NOT EXISTS enforcement_records (
    record_id VARCHAR(36) PRIMARY KEY,
    end_user_id VARCHAR(36),
    app_id VARCHAR(36) NOT NULL,
    action VARCHAR(32) NOT NULL,
    triggered_by_tag VARCHAR(32) NOT NULL,
    occurred_at DATETIME(3) NOT NULL,
    expires_at DATETIME(3),
    status VARCHAR(16) NOT NULL,
    released_at DATETIME(3),
    INDEX idx_enforcement_records_app_user_status (app_id, end_user_id, status)
);

CREATE TABLE IF NOT EXISTS redeem_codes (
    redeem_code_id VARCHAR(36) PRIMARY KEY,
    purchase_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    code_hash VARCHAR(64) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    expires_at DATETIME(3) NOT NULL,
    redeemed_by_end_user_id VARCHAR(36),
    redeemed_at DATETIME(3),
    revoked_at DATETIME(3),
    UNIQUE INDEX idx_redeem_codes_code_hash (code_hash),
    INDEX idx_redeem_codes_app_purchase (app_id, purchase_id),
    INDEX idx_redeem_codes_redeemed_by (redeemed_by_end_user_id)
);

CREATE TABLE IF NOT EXISTS coin_spends (
    spend_id VARCHAR(36) PRIMARY KEY,
    end_user_id VARCHAR(36),
    app_id VARCHAR(36) NOT NULL,
    op_id VARCHAR(64) NOT NULL,
    amount BIGINT NOT NULL,
    created_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_coin_spends_op (end_user_id, app_id, op_id)
);
