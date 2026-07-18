ALTER TABLE verification_codes
MODIFY COLUMN code VARCHAR(64) NOT NULL;

ALTER TABLE verification_codes
ADD COLUMN code_salt VARCHAR(32) NOT NULL DEFAULT '';

ALTER TABLE verification_codes
ADD COLUMN code_version VARCHAR(10) NOT NULL DEFAULT 'v1';
