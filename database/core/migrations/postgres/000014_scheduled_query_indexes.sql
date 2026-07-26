CREATE INDEX idx_orders_status_created_at ON orders(status, created_at);
CREATE INDEX idx_cloud_pushes_status_scheduled_at ON cloud_pushes(status, scheduled_at);
