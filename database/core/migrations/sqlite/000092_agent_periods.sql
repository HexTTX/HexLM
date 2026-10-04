-- Agent periods: one row per agent and month with his team's net sales, the grade it left him in
-- and the streaks that move grades and stop links.
-- AutoMigrate may already have made the table and its index; each statement is a no-op then.
CREATE TABLE IF NOT EXISTS agent_periods (
    period_id VARCHAR(36) PRIMARY KEY,
    agent_id VARCHAR(36) NOT NULL,
    currency VARCHAR(3) NOT NULL DEFAULT 'CNY',
    net_gmv_minor INTEGER NOT NULL,
    grade INTEGER NOT NULL,
    next_rate_bps INTEGER NOT NULL,
    low_streak INTEGER NOT NULL,
    zero_streak INTEGER NOT NULL,
    period_start DATETIME NOT NULL,
    created_at DATETIME NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_periods_agent_start ON agent_periods(agent_id, period_start);
