ALTER TABLE verification_codes
ALTER COLUMN code TYPE VARCHAR(64);

ALTER TABLE verification_codes
ADD COLUMN code_salt VARCHAR(32) NOT NULL DEFAULT '';

ALTER TABLE verification_codes
ADD COLUMN code_version VARCHAR(10) NOT NULL DEFAULT 'v1';
