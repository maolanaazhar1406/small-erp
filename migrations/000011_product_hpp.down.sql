ALTER TABLE products
    DROP COLUMN IF EXISTS margin_percent,
    DROP COLUMN IF EXISTS overhead_cost,
    DROP COLUMN IF EXISTS purchase_cost;
