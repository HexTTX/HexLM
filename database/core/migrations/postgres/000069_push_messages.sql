-- In-client messages waiting under an identity, the owner's sends they came from, and the texts
-- owners write for the scenes the server sends on its own; plus the entitlement indexes the
-- expiry and freeze reminders scan by. AutoMigrate may already have created them; every
-- statement is a no-op then.

CREATE TABLE IF NOT EXISTS push_messages (
    msg_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    end_user_id VARCHAR(36) NOT NULL,
    style_id BIGINT NOT NULL,
    priority VARCHAR(16) NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    acked_at TIMESTAMP WITH TIME ZONE,
    withdrawn_at TIMESTAMP WITH TIME ZONE,
    scene VARCHAR(32) NOT NULL DEFAULT '',
    scene_key TIMESTAMP WITH TIME ZONE,
    record_id VARCHAR(36),
    send_id VARCHAR(36)
);
CREATE INDEX IF NOT EXISTS idx_push_messages_app ON push_messages(app_id);
CREATE INDEX IF NOT EXISTS idx_push_messages_pending ON push_messages(end_user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_push_messages_created ON push_messages(created_at);
CREATE INDEX IF NOT EXISTS idx_push_messages_send ON push_messages(send_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_push_messages_scene ON push_messages(end_user_id, scene, scene_key);
CREATE TABLE IF NOT EXISTS push_sends (
    send_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    sender_account_id VARCHAR(36) NOT NULL,
    priority VARCHAR(16) NOT NULL,
    style_id BIGINT NOT NULL,
    content TEXT NOT NULL,
    target_count INTEGER NOT NULL,
    queued_count INTEGER NOT NULL,
    skip_opt_out INTEGER NOT NULL,
    skip_capped INTEGER NOT NULL,
    skip_full INTEGER NOT NULL,
    skip_held INTEGER NOT NULL,
    seen_count INTEGER NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    end_user_id VARCHAR(36),
    filter VARCHAR(255) NOT NULL DEFAULT '',
    withdrawn_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_push_sends_app_created ON push_sends(app_id, created_at);
CREATE TABLE IF NOT EXISTS reach_scene_texts (
    text_id VARCHAR(36) PRIMARY KEY,
    app_id VARCHAR(36) NOT NULL,
    scene VARCHAR(32) NOT NULL,
    variant VARCHAR(16) NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL,
    style_id BIGINT NOT NULL,
    content TEXT NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_reach_scene_texts_scene ON reach_scene_texts(app_id, scene, variant);
CREATE INDEX IF NOT EXISTS idx_entitlements_expires ON entitlements(expires_at);
CREATE INDEX IF NOT EXISTS idx_entitlements_freeze ON entitlements(freeze_until);
