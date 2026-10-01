-- Purchases replace the old product and order tables: every card batch, and later every sale,
-- hangs off a purchase. The old shop, order, supply order, promotion, refund, payment limit and
-- reconciliation tables go with their features, as do the agent balance columns that only paid
-- for supply orders. No data is carried over.
-- AutoMigrate may already have created purchases; every CREATE is a no-op then, and a column
-- drop is skipped where the column is already gone.
CREATE TABLE IF NOT EXISTS purchases (
    purchase_id VARCHAR(18) PRIMARY KEY,
    display_code VARCHAR(8) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36),
    organization_id VARCHAR(36),
    channel VARCHAR(16) NOT NULL,
    item_type VARCHAR(16) NOT NULL,
    item_code VARCHAR(64) NOT NULL,
    edition_id VARCHAR(36),
    quantity BIGINT NOT NULL DEFAULT 0,
    amount_minor BIGINT NOT NULL,
    currency VARCHAR(3) NOT NULL,
    pay_channel VARCHAR(16) NOT NULL DEFAULT '',
    merchant_config_id VARCHAR(36),
    platform_txn_id VARCHAR(64),
    ship_ref VARCHAR(64) NOT NULL DEFAULT '',
    note VARCHAR(255) NOT NULL DEFAULT '',
    sold_by_agent_id VARCHAR(36),
    buyer_agent_id VARCHAR(36),
    created_by VARCHAR(36) NOT NULL DEFAULT '',
    fulfilled_at TIMESTAMP WITH TIME ZONE,
    purchased_at TIMESTAMP WITH TIME ZONE NOT NULL,
    status VARCHAR(16) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_purchases_app_display ON purchases(app_id, display_code);
CREATE INDEX IF NOT EXISTS idx_purchases_app_purchased ON purchases(app_id, purchased_at);
CREATE INDEX IF NOT EXISTS idx_purchases_end_user ON purchases(end_user_id);
CREATE INDEX IF NOT EXISTS idx_purchases_organization ON purchases(organization_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchases_platform_txn ON purchases(platform_txn_id);
CREATE INDEX IF NOT EXISTS idx_purchases_sold_by_agent ON purchases(sold_by_agent_id);
CREATE INDEX IF NOT EXISTS idx_purchases_buyer_agent ON purchases(buyer_agent_id);
CREATE INDEX IF NOT EXISTS idx_purchases_status_purchased ON purchases(status, purchased_at);
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS product_legacy_limit_review_cases;
DROP TABLE IF EXISTS product_legacy_restriction_migration_audits;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS order_audit_logs;
DROP TABLE IF EXISTS order_fulfillments;
DROP TABLE IF EXISTS order_fulfillment_reconciliation_cases;
DROP TABLE IF EXISTS order_paid_time_reconciliation_cases;
DROP TABLE IF EXISTS supply_orders;
DROP TABLE IF EXISTS promotions;
DROP TABLE IF EXISTS promotion_usages;
DROP TABLE IF EXISTS sales_records;
DROP TABLE IF EXISTS balance_logs;
DROP TABLE IF EXISTS shop_order_accesses;
DROP TABLE IF EXISTS shop_order_sessions;
DROP TABLE IF EXISTS shop_order_password_failures;
DROP TABLE IF EXISTS shop_payment_receipts;
DROP TABLE IF EXISTS shop_notification_deliveries;
DROP TABLE IF EXISTS shop_notification_delivery_sequences;
DROP TABLE IF EXISTS payment_limit_buckets;
DROP TABLE IF EXISTS payment_limit_reservations;
DROP TABLE IF EXISTS payment_reconciliation_states;
DROP TABLE IF EXISTS payment_channel_reconciliation_cases;
DROP TABLE IF EXISTS refunds;
DROP TABLE IF EXISTS refund_reconciliation_cases;
DROP TABLE IF EXISTS outbox_tasks;
ALTER TABLE agents DROP COLUMN balance;
ALTER TABLE agents DROP COLUMN total_sales;
ALTER TABLE agents DROP COLUMN total_orders;
