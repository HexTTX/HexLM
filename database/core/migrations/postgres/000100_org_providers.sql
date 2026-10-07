-- Enterprise identity sources: the OIDC provider of a per-user organization, and the name the
-- provider gives each member on the member's key.
-- AutoMigrate may already have made it; each statement is a no-op or skipped then.
CREATE TABLE IF NOT EXISTS org_providers (
    provider_id VARCHAR(16) PRIMARY KEY,
    organization_id VARCHAR(36) NOT NULL,
    app_id VARCHAR(36) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    issuer_url VARCHAR(255) NOT NULL,
    client_id VARCHAR(255) NOT NULL,
    client_secret TEXT NOT NULL,
    authorization_endpoint VARCHAR(512) NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_org_providers_organization ON org_providers(organization_id);
CREATE INDEX IF NOT EXISTS idx_org_providers_app ON org_providers(app_id);
ALTER TABLE oauth_bindings ADD COLUMN display_name VARCHAR(128) NOT NULL DEFAULT '';