-- The admin UI stored points billing as 'point'; the server only recognises 'points'.
UPDATE apps SET billing_mode = 'points' WHERE billing_mode = 'point';