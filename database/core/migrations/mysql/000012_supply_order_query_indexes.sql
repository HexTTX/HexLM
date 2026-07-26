CREATE INDEX idx_supply_orders_user_agent_app_created ON supply_orders(user_id, agent_id, app_id, created_at DESC);
CREATE INDEX idx_supply_orders_user_agent_app_status ON supply_orders(user_id, agent_id, app_id, status);
CREATE INDEX idx_supply_orders_user_agent_created ON supply_orders(user_id, agent_id, created_at DESC);
