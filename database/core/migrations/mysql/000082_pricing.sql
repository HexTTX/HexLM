-- Price rows and tier feature maps: what each sellable item of a line costs now, and which
-- features each TIME tier unlocks while its time runs.
-- AutoMigrate may already have created them; every CREATE is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS prices (
    price_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    item_type VARCHAR(16) NOT NULL,
    item_code VARCHAR(64) NOT NULL,
    edition_id VARCHAR(36) NOT NULL DEFAULT '',
    amount_minor BIGINT NOT NULL,
    currency VARCHAR(3) NOT NULL,
    channels VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME(3) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_prices_key (app_id, item_type, item_code, edition_id)
);
CREATE TABLE IF NOT EXISTS tier_feature_maps (
    map_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    tier VARCHAR(16) NOT NULL,
    feat_codes VARCHAR(700) NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_tier_feature_maps_tier (app_id, tier)
);
