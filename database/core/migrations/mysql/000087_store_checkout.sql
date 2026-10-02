-- Store checkout: a store purchase keeps the buyer's sealed email until the order mail goes out,
-- what the channel handed over to pay with, the hash of the ticket a mobile payment comes back
-- with, and how far retrying its grant or its mail has gone.
-- AutoMigrate may already have made all of it; those statements are skipped then. MySQL
-- has no CREATE INDEX IF NOT EXISTS, so the two indexes are skipped where they exist.
ALTER TABLE purchases ADD COLUMN buyer_email VARCHAR(512) NOT NULL DEFAULT '';
ALTER TABLE purchases ADD COLUMN pay_entry TEXT;
ALTER TABLE purchases ADD COLUMN return_ticket VARCHAR(64);
ALTER TABLE purchases ADD COLUMN attempts INT NOT NULL DEFAULT 0;
ALTER TABLE purchases ADD COLUMN next_attempt_at DATETIME(3);
CREATE UNIQUE INDEX idx_purchases_return_ticket ON purchases(return_ticket);
CREATE INDEX idx_purchases_next_attempt ON purchases(next_attempt_at);
