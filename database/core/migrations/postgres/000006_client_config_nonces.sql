CREATE TABLE IF NOT EXISTS client_config_nonces (
    id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    nonce_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_client_config_nonces_app_hash
ON client_config_nonces(app_id, nonce_hash);

CREATE INDEX IF NOT EXISTS idx_client_config_nonces_expires_at
ON client_config_nonces(expires_at);
