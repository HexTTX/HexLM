CREATE TABLE IF NOT EXISTS shop_order_password_failures (
    key VARCHAR(128) PRIMARY KEY NOT NULL,
    failed_attempts INTEGER NOT NULL DEFAULT 0,
    window_started_at TIMESTAMP WITH TIME ZONE,
    cooldown_until TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX IF NOT EXISTS idx_shop_order_password_failure_cooldown
    ON shop_order_password_failures(cooldown_until);
