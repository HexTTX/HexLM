ALTER TABLE products ADD COLUMN max_quantity_per_order INTEGER NOT NULL DEFAULT 1;
UPDATE products SET max_quantity_per_order = 1
WHERE max_quantity_per_order < 1;
ALTER TABLE products DROP COLUMN limit_per_user;
