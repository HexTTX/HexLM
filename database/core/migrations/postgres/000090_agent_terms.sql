-- Agent terms: agents get a kind and an upline, their business terms and the owner's program get
-- their own tables, and the old level, discount and commission columns go. AutoMigrate may already
-- have made the columns and tables; each statement is skipped or a no-op then.
ALTER TABLE agents ADD COLUMN kind VARCHAR(16) NOT NULL DEFAULT 'Promoter';
ALTER TABLE agents ADD COLUMN parent_agent_id VARCHAR(36);
CREATE INDEX IF NOT EXISTS idx_agents_parent_agent_id ON agents(parent_agent_id);
ALTER TABLE agents DROP COLUMN level;
ALTER TABLE agents DROP COLUMN discount_rate;
ALTER TABLE agents DROP COLUMN commission_rate;
CREATE TABLE IF NOT EXISTS agent_terms (
    agent_id VARCHAR(36) PRIMARY KEY,
    rate_ladder TEXT,
    wholesale_discount_bps BIGINT,
    wholesale_min_qty BIGINT,
    updated_by VARCHAR(36) NOT NULL DEFAULT '',
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE TABLE IF NOT EXISTS agent_programs (
    user_id VARCHAR(36) PRIMARY KEY,
    currency VARCHAR(3) NOT NULL DEFAULT 'CNY',
    zero_streak_limit BIGINT NOT NULL,
    renew_window_days BIGINT NOT NULL,
    updated_by VARCHAR(36) NOT NULL DEFAULT '',
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
