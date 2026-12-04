-- Add indexes for hot retention, dashboard, and admin pagination queries.
CREATE INDEX IF NOT EXISTS idx_login_logs_created_at ON login_logs(created_at);
CREATE INDEX IF NOT EXISTS idx_end_users_created_at ON end_users(created_at);
CREATE INDEX IF NOT EXISTS idx_end_users_last_seen_at ON end_users(last_seen_at);
CREATE INDEX IF NOT EXISTS idx_push_messages_acked_at ON push_messages(acked_at);
CREATE INDEX IF NOT EXISTS idx_push_messages_withdrawn_at ON push_messages(withdrawn_at);
CREATE INDEX IF NOT EXISTS idx_reissue_credentials_expires_at ON reissue_credentials(expires_at);
