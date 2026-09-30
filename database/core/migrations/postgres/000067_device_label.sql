-- The display name a terminal reports for its device, kept on the device chain so an offline
-- device still shows it. AutoMigrate may already have added the column; it is skipped then.
ALTER TABLE reissue_credentials ADD COLUMN IF NOT EXISTS device_label VARCHAR(64) NOT NULL DEFAULT '';
