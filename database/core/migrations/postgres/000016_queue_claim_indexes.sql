CREATE INDEX idx_webhook_deliveries_status_created_at ON webhook_deliveries(status, created_at);
CREATE INDEX idx_refunds_status_next_retry_at ON refunds(status, next_retry_at);
