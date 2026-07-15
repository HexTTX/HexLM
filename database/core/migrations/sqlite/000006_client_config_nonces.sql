CREATE TABLE IF NOT EXISTS client_config_nonces (
    id TEXT PRIMARY KEY,
    app_id TEXT NOT NULL,
    nonce_hash TEXT NOT NULL,
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_client_config_nonces_app_hash
ON client_config_nonces(app_id, nonce_hash);

CREATE INDEX IF NOT EXISTS idx_client_config_nonces_expires_at
ON client_config_nonces(expires_at);
