-- Track the invitee's triggering purchase on invite_rewards so refunds can claw back minted reward cards.
ALTER TABLE invite_rewards ADD COLUMN IF NOT EXISTS trigger_purchase_id VARCHAR(36);
CREATE INDEX IF NOT EXISTS idx_invite_rewards_trigger_purchase_id ON invite_rewards(trigger_purchase_id);
