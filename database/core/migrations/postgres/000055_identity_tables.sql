-- End-user identities, credentials, entitlements, enforcement records, issued cards and coin spends.
-- AutoMigrate may already have created them; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS end_users (
    end_user_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    mode VARCHAR(16) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    promo_opt_out BOOLEAN NOT NULL,
    level_points BIGINT NOT NULL,
    level BIGINT NOT NULL,
    level_held_until TIMESTAMP WITH TIME ZONE,
    last_seen_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_end_users_app ON end_users(app_id);

CREATE TABLE IF NOT EXISTS credentials (
    credential_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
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
    contact_verified_at TIMESTAMP WITH TIME ZONE
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_end_user ON credentials(end_user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_app_user_name ON credentials(app_id, user_name);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_app_card ON credentials(app_id, card_number);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_app_dog ON credentials(app_id, dog_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_app_email ON credentials(app_id, email_digest);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_app_phone ON credentials(app_id, phone_digest);
CREATE INDEX IF NOT EXISTS idx_credentials_organization ON credentials(organization_id);

CREATE TABLE IF NOT EXISTS entitlements (
    entitlement_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE,
    active_tier VARCHAR(16) NOT NULL,
    coin_balance BIGINT NOT NULL,
    feat_codes VARCHAR(700) NOT NULL,
    freeze_until TIMESTAMP WITH TIME ZONE,
    active_edition_id VARCHAR(36),
    rebind_free_used BIGINT NOT NULL,
    rebind_period_start TIMESTAMP WITH TIME ZONE,
    trial_grant BOOLEAN NOT NULL,
    revision BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_entitlements_app ON entitlements(app_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_entitlements_end_user ON entitlements(end_user_id);

CREATE TABLE IF NOT EXISTS enforcement_records (
    record_id VARCHAR(36) PRIMARY KEY,
    end_user_id VARCHAR(36),
    app_id VARCHAR(36) NOT NULL,
    action VARCHAR(32) NOT NULL,
    triggered_by_tag VARCHAR(32) NOT NULL,
    occurred_at TIMESTAMP WITH TIME ZONE NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE,
    status VARCHAR(16) NOT NULL,
    released_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_enforcement_records_app_user_status ON enforcement_records(app_id, end_user_id, status);

CREATE TABLE IF NOT EXISTS redeem_codes (
    redeem_code_id VARCHAR(36) PRIMARY KEY,
    purchase_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    code_hash VARCHAR(64) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    redeemed_by_end_user_id VARCHAR(36),
    redeemed_at TIMESTAMP WITH TIME ZONE,
    revoked_at TIMESTAMP WITH TIME ZONE
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_redeem_codes_code_hash ON redeem_codes(code_hash);
CREATE INDEX IF NOT EXISTS idx_redeem_codes_app_purchase ON redeem_codes(app_id, purchase_id);
CREATE INDEX IF NOT EXISTS idx_redeem_codes_redeemed_by ON redeem_codes(redeemed_by_end_user_id);

CREATE TABLE IF NOT EXISTS coin_spends (
    spend_id VARCHAR(36) PRIMARY KEY,
    end_user_id VARCHAR(36),
    app_id VARCHAR(36) NOT NULL,
    op_id VARCHAR(64) NOT NULL,
    amount BIGINT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_coin_spends_op ON coin_spends(end_user_id, app_id, op_id);
