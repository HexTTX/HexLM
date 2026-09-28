-- One row each time an agent fetches the card numbers of a processed supply order; no numbers are kept.
-- AutoMigrate may already have created the table; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS card_fetch_records (
    fetch_id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    user_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    agent_id VARCHAR(36) NOT NULL,
    agent_name VARCHAR(64) NOT NULL,
    supply_order_no VARCHAR(36) NOT NULL,
    purchase_id VARCHAR(36) NOT NULL,
    product_name VARCHAR(100) NOT NULL,
    card_count BIGINT NOT NULL,
    ip VARCHAR(45) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_card_fetch_records_user_created ON card_fetch_records(user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_card_fetch_records_app ON card_fetch_records(app_id);
CREATE INDEX IF NOT EXISTS idx_card_fetch_records_agent ON card_fetch_records(agent_id);
