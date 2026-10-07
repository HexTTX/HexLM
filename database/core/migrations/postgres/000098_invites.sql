-- Invite codes: each identity's own code and whose code it signed up with, the line's invite
-- reward settings and what each invited identity's first payment earned its inviter.
-- AutoMigrate may already have made all of it; each statement is a no-op or skipped then.
ALTER TABLE signup_policies ADD COLUMN invite_enabled BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE signup_policies ADD COLUMN invite_minutes BIGINT NOT NULL DEFAULT 0;
ALTER TABLE signup_policies ADD COLUMN invite_coin BIGINT NOT NULL DEFAULT 0;
ALTER TABLE signup_policies ADD COLUMN invite_monthly_cap BIGINT NOT NULL DEFAULT 5;
ALTER TABLE end_users ADD COLUMN invite_code VARCHAR(8);
ALTER TABLE end_users ADD COLUMN invited_by VARCHAR(36);
CREATE UNIQUE INDEX IF NOT EXISTS idx_end_users_app_invite ON end_users(app_id, invite_code);
CREATE INDEX IF NOT EXISTS idx_end_users_invited_by ON end_users(invited_by);
CREATE TABLE IF NOT EXISTS invite_rewards (
    reward_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    inviter_id VARCHAR(36) NOT NULL,
    invitee_id VARCHAR(36) NOT NULL,
    status VARCHAR(16) NOT NULL,
    purchase_id VARCHAR(18),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_invite_rewards_invitee ON invite_rewards(invitee_id);
CREATE INDEX IF NOT EXISTS idx_invite_rewards_inviter_created ON invite_rewards(inviter_id, created_at);