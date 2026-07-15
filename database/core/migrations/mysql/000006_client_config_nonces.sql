CREATE TABLE IF NOT EXISTS client_config_nonces (
    id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    nonce_hash CHAR(64) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    created_at DATETIME(6) NOT NULL
);

CREATE UNIQUE INDEX idx_client_config_nonces_app_hash
ON client_config_nonces(app_id, nonce_hash);

CREATE INDEX idx_client_config_nonces_expires_at
ON client_config_nonces(expires_at);
