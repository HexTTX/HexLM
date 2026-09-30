-- Third-party keys of end users: one row per personal sign-in account bound to an identity.
-- AutoMigrate may already have created the table; every statement is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the indexes sit inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS oauth_bindings (
    id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    issuer VARCHAR(16) NOT NULL,
    subject_id VARCHAR(128) NOT NULL,
    owner_id VARCHAR(36) NOT NULL,
    bound_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_oauth_bindings_subject (app_id, issuer, subject_id),
    UNIQUE INDEX idx_oauth_bindings_user_issuer (app_id, end_user_id, issuer),
    INDEX idx_oauth_bindings_owner_issuer (owner_id, issuer)
);
