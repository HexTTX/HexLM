-- Drops the per-line client keys and encryption mode of the removed JSON client protocol.
-- The terminal protocol keys every software version instead. No data is kept.
ALTER TABLE apps DROP COLUMN IF EXISTS encryption_mode;
ALTER TABLE apps DROP COLUMN IF EXISTS secret_key;
ALTER TABLE apps DROP COLUMN IF EXISTS obfuscation_key;
ALTER TABLE apps DROP COLUMN IF EXISTS sign_key;
ALTER TABLE apps DROP COLUMN IF EXISTS sign_key_encrypted;
ALTER TABLE apps DROP COLUMN IF EXISTS secret_key_encrypted;
ALTER TABLE apps DROP COLUMN IF EXISTS obfuscation_key_encrypted;
ALTER TABLE apps DROP COLUMN IF EXISTS mlkem_private_key_encrypted;
ALTER TABLE apps DROP COLUMN IF EXISTS ed_private_key_encrypted;
ALTER TABLE apps DROP COLUMN IF EXISTS encrypted_session_key;
ALTER TABLE apps DROP COLUMN IF EXISTS mlkem_public_key;
ALTER TABLE apps DROP COLUMN IF EXISTS mlkem_private_key;
ALTER TABLE apps DROP COLUMN IF EXISTS ed_public_key;
ALTER TABLE apps DROP COLUMN IF EXISTS ed_private_key;
ALTER TABLE apps DROP COLUMN IF EXISTS x25519_public_key;
ALTER TABLE apps DROP COLUMN IF EXISTS x25519_private_key;
ALTER TABLE apps DROP COLUMN IF EXISTS x25519_private_key_encrypted;
