CREATE TABLE IF NOT EXISTS shop_order_password_failures (
    `key` VARCHAR(128) PRIMARY KEY NOT NULL,
    failed_attempts INT NOT NULL DEFAULT 0,
    window_started_at DATETIME(6) NULL,
    cooldown_until DATETIME(6) NULL,
    created_at DATETIME(6) NULL,
    updated_at DATETIME(6) NULL,
    INDEX idx_shop_order_password_failure_cooldown (cooldown_until)
);
