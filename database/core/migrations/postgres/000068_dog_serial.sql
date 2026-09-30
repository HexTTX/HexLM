-- The serial printed on a hardware key, which the console shows and searches by, and the algorithm
-- the key signs with. AutoMigrate may already have added them; each statement is skipped then.
ALTER TABLE credentials ADD COLUMN IF NOT EXISTS dog_serial VARCHAR(64);
ALTER TABLE credentials ADD COLUMN IF NOT EXISTS dog_key_ver VARCHAR(16);
CREATE UNIQUE INDEX IF NOT EXISTS idx_credentials_app_dog_serial ON credentials(app_id, dog_serial);
