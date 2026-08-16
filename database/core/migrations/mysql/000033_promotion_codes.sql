ALTER TABLE promotions ADD COLUMN code VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE promotions ADD COLUMN code_key VARCHAR(64) GENERATED ALWAYS AS (NULLIF(code, '')) STORED;
CREATE UNIQUE INDEX idx_promotions_app_code ON promotions(app_id, code_key);
