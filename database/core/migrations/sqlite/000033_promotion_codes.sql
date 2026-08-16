ALTER TABLE promotions ADD COLUMN code VARCHAR(64) NOT NULL DEFAULT '';
CREATE UNIQUE INDEX idx_promotions_app_code ON promotions(app_id, code) WHERE code <> '';
