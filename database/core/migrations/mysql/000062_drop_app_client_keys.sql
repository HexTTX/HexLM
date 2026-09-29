-- Drops the per-line client keys and encryption mode of the removed JSON client protocol.
-- The terminal protocol keys every software version instead. No data is kept.
ALTER TABLE apps DROP COLUMN encryption_mode;
ALTER TABLE apps DROP COLUMN secret_key;
ALTER TABLE apps DROP COLUMN obfuscation_key;
ALTER TABLE apps DROP COLUMN sign_key;
ALTER TABLE apps DROP COLUMN sign_key_encrypted;
ALTER TABLE apps DROP COLUMN secret_key_encrypted;
ALTER TABLE apps DROP COLUMN obfuscation_key_encrypted;
ALTER TABLE apps DROP COLUMN mlkem_private_key_encrypted;
ALTER TABLE apps DROP COLUMN ed_private_key_encrypted;
ALTER TABLE apps DROP COLUMN encrypted_session_key;
ALTER TABLE apps DROP COLUMN mlkem_public_key;
ALTER TABLE apps DROP COLUMN mlkem_private_key;
ALTER TABLE apps DROP COLUMN ed_public_key;
ALTER TABLE apps DROP COLUMN ed_private_key;
ALTER TABLE apps DROP COLUMN x25519_public_key;
ALTER TABLE apps DROP COLUMN x25519_private_key;
ALTER TABLE apps DROP COLUMN x25519_private_key_encrypted;
