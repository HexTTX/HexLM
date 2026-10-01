-- Reconciliation runs: one row per direct merchant config and bill day, recording how far
-- that day's bill got. AutoMigrate may already have made the table; it is created only if missing.
CREATE TABLE IF NOT EXISTS recon_runs (
    merchant_config_id VARCHAR(16) NOT NULL,
    bill_date VARCHAR(10) NOT NULL,
    status VARCHAR(16) NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    bill_rows INTEGER NOT NULL DEFAULT 0,
    cases_opened INTEGER NOT NULL DEFAULT 0,
    error VARCHAR(500) NOT NULL DEFAULT '',
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (merchant_config_id, bill_date)
);
