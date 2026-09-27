-- Normalize historical plaintext encryption mode aliases.
UPDATE apps
SET encryption_mode = 'plain'
WHERE encryption_mode IN ('stone', 'stoneage');
