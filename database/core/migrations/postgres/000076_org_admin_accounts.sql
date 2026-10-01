-- Enterprise admin accounts are console accounts tied to the one organization they manage.
-- AutoMigrate may already have added the column and its index; each statement is skipped then.
ALTER TABLE users ADD COLUMN IF NOT EXISTS organization_id VARCHAR(36);
CREATE INDEX IF NOT EXISTS idx_users_organization ON users (organization_id);
