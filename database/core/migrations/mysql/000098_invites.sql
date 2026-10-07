-- Invite codes: each identity's own code and whose code it signed up with, the line's invite
-- reward settings and what each invited identity's first payment earned its inviter.
-- AutoMigrate may already have made all of it; each statement is a no-op or skipped then. MySQL
-- has no CREATE INDEX IF NOT EXISTS: the end_users indexes are skipped where they exist, and the
-- invite_rewards indexes sit inside CREATE TABLE.
ALTER TABLE signup_policies ADD COLUMN invite_enabled BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE signup_policies ADD COLUMN invite_minutes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE signup_policies ADD COLUMN invite_coin BIGINT NOT NULL DEFAULT 0;
ALTER TABLE signup_policies ADD COLUMN invite_monthly_cap BIGINT NOT NULL DEFAULT 5;
ALTER TABLE end_users ADD COLUMN invite_code VARCHAR(8) NULL;
ALTER TABLE end_users ADD COLUMN invited_by VARCHAR(36) NULL;
CREATE UNIQUE INDEX idx_end_users_app_invite ON end_users(app_id, invite_code);
CREATE INDEX idx_end_users_invited_by ON end_users(invited_by);
CREATE TABLE IF NOT EXISTS invite_rewards (
    reward_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    inviter_id VARCHAR(36) NOT NULL,
    invitee_id VARCHAR(36) NOT NULL,
    status VARCHAR(16) NOT NULL,
    purchase_id VARCHAR(18) NULL,
    created_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_invite_rewards_invitee (invitee_id),
    INDEX idx_invite_rewards_inviter_created (inviter_id, created_at)
);