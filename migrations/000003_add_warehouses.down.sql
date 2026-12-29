-- Rollback warehouse support and aggregate inventory back per product

DROP INDEX IF EXISTS idx_so_warehouse;
DROP INDEX IF EXISTS idx_gr_warehouse;
DROP INDEX IF EXISTS idx_sm_warehouse;
DROP INDEX IF EXISTS idx_inventory_warehouse;

ALTER TABLE sales_orders DROP COLUMN IF EXISTS warehouse_id;

ALTER TABLE goods_receipts DROP CONSTRAINT IF EXISTS uq_goods_receipts_po_id;
ALTER TABLE goods_receipts DROP COLUMN IF EXISTS warehouse_id;

ALTER TABLE stock_movements DROP COLUMN IF EXISTS warehouse_id;

ALTER TABLE inventory DROP CONSTRAINT IF EXISTS uq_inventory_product_warehouse;

-- Merge multi-warehouse rows per product so UNIQUE(product_id) can be restored
WITH totals AS (
    SELECT product_id, MIN(id) AS keep_id, SUM(quantity) AS total_qty, MAX(last_updated) AS last_upd
    FROM inventory
    GROUP BY product_id
)
UPDATE inventory i
SET quantity = t.total_qty, last_updated = t.last_upd
FROM totals t
WHERE i.id = t.keep_id;

DELETE FROM inventory i
USING (
    SELECT product_id, MIN(id) AS keep_id
    FROM inventory
    GROUP BY product_id
) t
WHERE i.product_id = t.product_id AND i.id <> t.keep_id;

ALTER TABLE inventory DROP COLUMN IF EXISTS warehouse_id;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'inventory_product_id_key'
    ) THEN
        ALTER TABLE inventory
            ADD CONSTRAINT inventory_product_id_key UNIQUE (product_id);
    END IF;
END $$;

DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE name IN ('inventory:update', 'inventory:delete'));

DELETE FROM permissions
WHERE name IN ('inventory:update', 'inventory:delete');

DROP TABLE IF EXISTS warehouses;
