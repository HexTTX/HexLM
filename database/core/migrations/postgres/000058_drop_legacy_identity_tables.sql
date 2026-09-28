-- Drops the legacy user, card and log tables the identity refactor replaced, the per-minute
-- settlement cursor and the stored supply order card numbers, and renames
-- order_fulfillments.card_id to redeem_code_id. No data from these tables is kept.
-- AutoMigrate may already have added redeem_code_id and its index; those statements are skipped then.
DROP TABLE IF EXISTS license_users;
DROP TABLE IF EXISTS cards;
DROP TABLE IF EXISTS compensation_records;
DROP TABLE IF EXISTS agent_audit_records;
DROP TABLE IF EXISTS client_config_nonces;
DROP TABLE IF EXISTS activation_logs;
DROP TABLE IF EXISTS unbind_logs;
DROP TABLE IF EXISTS trial_records;
DROP TABLE IF EXISTS recharge_logs;
DROP TABLE IF EXISTS transfer_logs;
DROP TABLE IF EXISTS auth_query_logs;
DROP TABLE IF EXISTS change_password_logs;
DROP TABLE IF EXISTS forget_password_logs;
DROP TABLE IF EXISTS billing_operations;
DROP INDEX IF EXISTS idx_session_settlement;
ALTER TABLE sessions DROP COLUMN IF EXISTS last_settled_at;
ALTER TABLE supply_orders DROP COLUMN IF EXISTS cards;
ALTER TABLE order_fulfillments ADD COLUMN IF NOT EXISTS redeem_code_id VARCHAR(36);
UPDATE order_fulfillments SET redeem_code_id = card_id WHERE redeem_code_id IS NULL;
DROP INDEX IF EXISTS idx_order_fulfillment_card;
CREATE UNIQUE INDEX IF NOT EXISTS idx_order_fulfillment_redeem_code ON order_fulfillments(redeem_code_id);
ALTER TABLE order_fulfillments DROP COLUMN IF EXISTS card_id;
