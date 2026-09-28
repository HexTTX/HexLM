-- Drops the unlimited-points flag from products, sales orders and supply orders. A card
-- grants either time or coins, and coins have no unlimited tier.
ALTER TABLE products DROP COLUMN IF EXISTS is_unlimited_points;
ALTER TABLE orders DROP COLUMN IF EXISTS is_unlimited_points;
ALTER TABLE supply_orders DROP COLUMN IF EXISTS is_unlimited_points;
