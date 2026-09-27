-- The owner's third-party sign-in apps, one per issuer.
-- AutoMigrate may already have created them; every statement is a no-op then.

CREATE TABLE IF NOT EXISTS oauth_apps (
    id VARCHAR(36) PRIMARY KEY,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE,
    user_id VARCHAR(36) NOT NULL,
    issuer VARCHAR(16) NOT NULL,
    app_id VARCHAR(100) NOT NULL,
    app_secret TEXT NOT NULL,
    enabled BOOLEAN NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_oauth_apps_owner_issuer ON oauth_apps(user_id, issuer);
