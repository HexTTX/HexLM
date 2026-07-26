CREATE INDEX idx_script_error_user_app_created ON script_error_logs(user_id, app_id, created_at DESC);
