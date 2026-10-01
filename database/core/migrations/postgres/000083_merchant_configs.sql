-- Merchant configs replace the old payment channels: one row per merchant number of an owner,
-- and each line keeps which config every wallet uses. Nothing is carried over from
-- payment_channels; there are no live users yet.
-- AutoMigrate may already have created the new table and column; those statements are skipped then.
DROP TABLE IF EXISTS payment_channels;
CREATE TABLE IF NOT EXISTS merchant_configs (
    merchant_config_id VARCHAR(16) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    name VARCHAR(120) NOT NULL,
    pay_channel VARCHAR(16) NOT NULL,
    wallet VARCHAR(16) NOT NULL,
    merchant_id VARCHAR(64) NOT NULL,
    app_id VARCHAR(64) NOT NULL DEFAULT '',
    merchant_key TEXT NOT NULL,
    channel_key TEXT NOT NULL,
    merchant_key_serial VARCHAR(64) NOT NULL DEFAULT '',
    api_v3_key TEXT NOT NULL,
    verify_mode VARCHAR(16) NOT NULL DEFAULT '',
    channel_key_id VARCHAR(64) NOT NULL DEFAULT '',
    daily_cap_minor BIGINT,
    is_default BOOLEAN NOT NULL,
    status VARCHAR(16) NOT NULL,
    test_result VARCHAR(255) NOT NULL DEFAULT '',
    tested_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_merchant_configs_number ON merchant_configs(user_id, pay_channel, merchant_id);
CREATE INDEX IF NOT EXISTS idx_merchant_configs_owner_wallet ON merchant_configs(user_id, wallet);
ALTER TABLE apps ADD COLUMN pay_refs VARCHAR(128) NOT NULL DEFAULT '';
