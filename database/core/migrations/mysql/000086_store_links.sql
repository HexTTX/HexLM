-- Store links replace the old shop link table and the shop keys on lines: every StoreID is its
-- own row, and a replaced link is retired rather than overwritten so it can answer with a 301.
-- Owners get their first link at startup. No data is carried over.
-- AutoMigrate may already have created store_links; the CREATE statements are no-ops then, and a
-- column drop is skipped where the column is already gone.
DROP TABLE IF EXISTS shop_links;
ALTER TABLE apps DROP COLUMN shop_key;
ALTER TABLE apps DROP COLUMN legacy_shop_key;
CREATE TABLE IF NOT EXISTS store_links (
    store_id VARCHAR(18) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    agent_id VARCHAR(36),
    status VARCHAR(16) NOT NULL,
    active_key VARCHAR(80),
    created_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_store_links_active (active_key),
    INDEX idx_store_links_app (app_id),
    INDEX idx_store_links_agent (agent_id)
);
