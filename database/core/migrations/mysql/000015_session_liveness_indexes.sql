CREATE INDEX idx_sessions_status_heartbeat ON sessions(status, last_heartbeat_at);
