-- Covering index for ObserveAuth link-density lookups by (app_id, device_id) without scanning every chain on the line.
CREATE INDEX IF NOT EXISTS idx_reissue_credentials_app_device ON reissue_credentials(app_id, device_id, end_user_id);
