-- Agent periods: one row per agent and month with his team's net sales, the grade it left him in
-- and the streaks that move grades and stop links.
-- AutoMigrate may already have made the table; the CREATE is a no-op then. MySQL has no
-- CREATE INDEX IF NOT EXISTS, so the index sits inside CREATE TABLE.
CREATE TABLE IF NOT EXISTS agent_periods (
    period_id VARCHAR(36) PRIMARY KEY,
    agent_id VARCHAR(36) NOT NULL,
    currency VARCHAR(3) NOT NULL DEFAULT 'CNY',
    net_gmv_minor BIGINT NOT NULL,
    grade BIGINT NOT NULL,
    next_rate_bps BIGINT NOT NULL,
    low_streak BIGINT NOT NULL,
    zero_streak BIGINT NOT NULL,
    period_start DATETIME(3) NOT NULL,
    created_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_agent_periods_agent_start (agent_id, period_start)
);
