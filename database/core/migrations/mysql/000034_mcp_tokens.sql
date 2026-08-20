CREATE TABLE IF NOT EXISTS mcp_tokens (
    token_id VARCHAR(36) PRIMARY KEY,
    owner_user_id VARCHAR(36) NOT NULL,
    name VARCHAR(80) NOT NULL,
    prefix VARCHAR(32) NOT NULL,
    token_hash VARCHAR(64) NOT NULL,
    permission_level VARCHAR(20) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    revoked_at DATETIME(6) NULL,
    last_used_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL
);

CREATE UNIQUE INDEX idx_mcp_tokens_prefix ON mcp_tokens(prefix);
CREATE UNIQUE INDEX idx_mcp_tokens_token_hash ON mcp_tokens(token_hash);
CREATE INDEX idx_mcp_tokens_owner_created ON mcp_tokens(owner_user_id, created_at);
CREATE INDEX idx_mcp_tokens_expiry ON mcp_tokens(expires_at);
CREATE INDEX idx_mcp_tokens_revoked_at ON mcp_tokens(revoked_at);
