ALTER TABLE webhook_deliveries
ADD COLUMN claim_expires_at TIMESTAMP WITH TIME ZONE;

CREATE INDEX idx_webhook_deliveries_claim_expires_at
ON webhook_deliveries(claim_expires_at);
