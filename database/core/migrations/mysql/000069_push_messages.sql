-- In-client messages waiting under an identity, the owner's sends they came from, and the texts
-- owners write for the scenes the server sends on its own; plus the entitlement indexes the
-- expiry and freeze reminders scan by. AutoMigrate may already have created them; the tables are
-- no-ops then and the two entitlement indexes are skipped. MySQL has no CREATE INDEX IF NOT
-- EXISTS, so the table indexes sit inside CREATE TABLE.

CREATE TABLE IF NOT EXISTS push_messages (
    msg_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    style_id INT UNSIGNED NOT NULL,
    priority VARCHAR(16) NOT NULL,
    content TEXT NOT NULL,
    created_at DATETIME(3) NOT NULL,
    acked_at DATETIME(3) NULL,
    withdrawn_at DATETIME(3) NULL,
    scene VARCHAR(32) NOT NULL DEFAULT '',
    scene_key DATETIME(3) NULL,
    record_id VARCHAR(36) NULL,
    send_id VARCHAR(36) NULL,
    INDEX idx_push_messages_app (app_id),
    INDEX idx_push_messages_pending (end_user_id, created_at),
    INDEX idx_push_messages_created (created_at),
    INDEX idx_push_messages_send (send_id),
    UNIQUE INDEX idx_push_messages_scene (end_user_id, scene, scene_key)
);
CREATE TABLE IF NOT EXISTS push_sends (
    send_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    sender_account_id VARCHAR(36) NOT NULL,
    priority VARCHAR(16) NOT NULL,
    style_id INT UNSIGNED NOT NULL,
    content TEXT NOT NULL,
    target_count INT NOT NULL,
    queued_count INT NOT NULL,
    skip_opt_out INT NOT NULL,
    skip_capped INT NOT NULL,
    skip_full INT NOT NULL,
    skip_held INT NOT NULL,
    seen_count INT NOT NULL,
    created_at DATETIME(3) NOT NULL,
    end_user_id VARCHAR(36) NULL,
    filter VARCHAR(255) NOT NULL DEFAULT '',
    withdrawn_at DATETIME(3) NULL,
    INDEX idx_push_sends_app_created (app_id, created_at)
);
CREATE TABLE IF NOT EXISTS reach_scene_texts (
    text_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    scene VARCHAR(32) NOT NULL,
    variant VARCHAR(16) NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL,
    style_id INT UNSIGNED NOT NULL,
    content TEXT NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    UNIQUE INDEX idx_reach_scene_texts_scene (app_id, scene, variant)
);
CREATE INDEX idx_entitlements_expires ON entitlements(expires_at);
CREATE INDEX idx_entitlements_freeze ON entitlements(freeze_until);
