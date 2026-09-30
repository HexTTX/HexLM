-- The serial printed on a hardware key, which the console shows and searches by, and the algorithm
-- the key signs with. AutoMigrate may already have added them; each statement is skipped then.

ALTER TABLE credentials ADD COLUMN dog_serial VARCHAR(64) NULL;
ALTER TABLE credentials ADD COLUMN dog_key_ver VARCHAR(16) NULL;
CREATE UNIQUE INDEX idx_credentials_app_dog_serial ON credentials(app_id, dog_serial);
