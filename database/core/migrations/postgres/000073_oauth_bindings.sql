-- Third-party keys of end users: one row per personal sign-in account bound to an identity.
-- AutoMigrate may already have created the table; every statement is a no-op then.
CREATE TABLE IF NOT EXISTS oauth_bindings (
    id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    issuer VARCHAR(16) NOT NULL,
    subject_id VARCHAR(128) NOT NULL,
    owner_id VARCHAR(36) NOT NULL,
    bound_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_oauth_bindings_subject ON oauth_bindings(app_id, issuer, subject_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_oauth_bindings_user_issuer ON oauth_bindings(app_id, end_user_id, issuer);
CREATE INDEX IF NOT EXISTS idx_oauth_bindings_owner_issuer ON oauth_bindings(owner_id, issuer);
