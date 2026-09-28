-- Moves the sign-up switch to apps.oauth_signup and the sign-up gift to signup_policies, and drops
-- the app columns that no longer have a page or a reader: the per-line heartbeat (the interval is
-- a platform setting now), device binding, the old unbind, reset, trial and concurrency settings,
-- automatic delivery (always on), the stock alert and the app-level version fields.
-- Stored values are not carried over. AutoMigrate may already have added the new columns.
ALTER TABLE apps ADD COLUMN IF NOT EXISTS oauth_signup VARCHAR(16) NOT NULL DEFAULT 'bind_only';
ALTER TABLE signup_policies ADD COLUMN IF NOT EXISTS gift_enabled BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE signup_policies ADD COLUMN IF NOT EXISTS gift_minutes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE signup_policies ADD COLUMN IF NOT EXISTS gift_coin BIGINT NOT NULL DEFAULT 0;
ALTER TABLE apps DROP COLUMN IF EXISTS heartbeat_interval;
ALTER TABLE apps DROP COLUMN IF EXISTS adaptive_heartbeat;
ALTER TABLE apps DROP COLUMN IF EXISTS min_heartbeat;
ALTER TABLE apps DROP COLUMN IF EXISTS max_heartbeat;
ALTER TABLE apps DROP COLUMN IF EXISTS bind_device;
ALTER TABLE apps DROP COLUMN IF EXISTS max_unbinds_daily;
ALTER TABLE apps DROP COLUMN IF EXISTS unbind_cost;
ALTER TABLE apps DROP COLUMN IF EXISTS unbind_cost_time;
ALTER TABLE apps DROP COLUMN IF EXISTS default_unbind_quota;
ALTER TABLE apps DROP COLUMN IF EXISTS log_cost;
ALTER TABLE apps DROP COLUMN IF EXISTS allow_expired_login;
ALTER TABLE apps DROP COLUMN IF EXISTS captcha_scenes;
ALTER TABLE apps DROP COLUMN IF EXISTS auth_methods;
ALTER TABLE apps DROP COLUMN IF EXISTS reset_code_cooldown;
ALTER TABLE apps DROP COLUMN IF EXISTS reset_code_daily_limit;
ALTER TABLE apps DROP COLUMN IF EXISTS reset_fail_lock_minutes;
ALTER TABLE apps DROP COLUMN IF EXISTS reset_fail_max_attempts;
ALTER TABLE apps DROP COLUMN IF EXISTS reset_daily_limit;
ALTER TABLE apps DROP COLUMN IF EXISTS reset_limit_cycle_days;
ALTER TABLE apps DROP COLUMN IF EXISTS allow_multi_instance;
ALTER TABLE apps DROP COLUMN IF EXISTS allow_multi_device;
ALTER TABLE apps DROP COLUMN IF EXISTS max_instances;
ALTER TABLE apps DROP COLUMN IF EXISTS max_devices;
ALTER TABLE apps DROP COLUMN IF EXISTS allow_register;
ALTER TABLE apps DROP COLUMN IF EXISTS allow_trial;
ALTER TABLE apps DROP COLUMN IF EXISTS trial_time;
ALTER TABLE apps DROP COLUMN IF EXISTS trial_points;
ALTER TABLE apps DROP COLUMN IF EXISTS trial_card_type;
ALTER TABLE apps DROP COLUMN IF EXISTS trial_limit_enabled;
ALTER TABLE apps DROP COLUMN IF EXISTS trial_limit;
ALTER TABLE apps DROP COLUMN IF EXISTS market_auto_deliver;
ALTER TABLE apps DROP COLUMN IF EXISTS market_stock_alert;
ALTER TABLE apps DROP COLUMN IF EXISTS version;
ALTER TABLE apps DROP COLUMN IF EXISTS min_version;
ALTER TABLE apps DROP COLUMN IF EXISTS force_update;
