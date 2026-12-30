-- Add HPP (cost of goods) components to products.
-- HPP/unit = purchase_cost + overhead_cost
-- selling price suggestion = HPP * (1 + margin_percent/100)

ALTER TABLE products
    ADD COLUMN IF NOT EXISTS purchase_cost DECIMAL(15,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS overhead_cost DECIMAL(15,2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS margin_percent DECIMAL(5,2) NOT NULL DEFAULT 0;

-- Backfill: existing cost treated as purchase cost/HPP baseline.
UPDATE products
SET purchase_cost = cost
WHERE purchase_cost = 0 AND cost > 0;
