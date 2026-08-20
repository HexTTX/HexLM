ALTER TABLE mcp_tokens ADD COLUMN owner_type VARCHAR(20) NOT NULL DEFAULT 'admin' AFTER token_id;
UPDATE mcp_tokens SET owner_type = 'admin' WHERE owner_type IS NULL OR owner_type = '';
CREATE INDEX idx_mcp_tokens_owner_type_created ON mcp_tokens(owner_type, owner_user_id, created_at);
