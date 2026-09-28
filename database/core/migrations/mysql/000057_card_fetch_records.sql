-- One row each time an agent fetches the card numbers of a processed supply order; no numbers are kept.
-- AutoMigrate may already have created the table; the statement is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.

CREATE TABLE IF NOT EXISTS card_fetch_records (
    fetch_id VARCHAR(36) PRIMARY KEY,
    created_at DATETIME(3) NOT NULL,
    user_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    agent_id VARCHAR(36) NOT NULL,
    agent_name VARCHAR(64) NOT NULL,
    supply_order_no VARCHAR(36) NOT NULL,
    purchase_id VARCHAR(36) NOT NULL,
    product_name VARCHAR(100) NOT NULL,
    card_count BIGINT NOT NULL,
    ip VARCHAR(45) NOT NULL,
    INDEX idx_card_fetch_records_user_created (user_id, created_at),
    INDEX idx_card_fetch_records_app (app_id),
    INDEX idx_card_fetch_records_agent (agent_id)
);
