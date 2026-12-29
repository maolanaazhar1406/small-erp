-- ============================================================
-- WAREHOUSES & PER-WAREHOUSE INVENTORY
-- ============================================================

CREATE TABLE IF NOT EXISTS warehouses (
    id SERIAL PRIMARY KEY,
    code VARCHAR(50) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    address TEXT,
    description TEXT,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- Default warehouse for backfilling existing records
INSERT INTO warehouses (code, name, address, description)
VALUES ('WH-MAIN', 'Gudang Utama', '', 'Gudang default untuk stok yang sudah ada')
ON CONFLICT (code) DO NOTHING;

-- Complete inventory CRUD permissions for warehouse management
INSERT INTO permissions (name, description) VALUES
    ('inventory:update', 'Update warehouses and inventory settings'),
    ('inventory:delete', 'Delete warehouses')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.name IN ('admin', 'manager')
  AND p.name IN ('inventory:update', 'inventory:delete')
ON CONFLICT DO NOTHING;

-- Inventory: move from UNIQUE(product_id) to UNIQUE(product_id, warehouse_id)
ALTER TABLE inventory
    ADD COLUMN IF NOT EXISTS warehouse_id INT REFERENCES warehouses(id);

UPDATE inventory
SET warehouse_id = (SELECT id FROM warehouses WHERE code = 'WH-MAIN')
WHERE warehouse_id IS NULL;

ALTER TABLE inventory
    ALTER COLUMN warehouse_id SET NOT NULL;

ALTER TABLE inventory
    DROP CONSTRAINT IF EXISTS inventory_product_id_key;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'uq_inventory_product_warehouse'
    ) THEN
        ALTER TABLE inventory
            ADD CONSTRAINT uq_inventory_product_warehouse UNIQUE (product_id, warehouse_id);
    END IF;
END $$;

-- Stock movements: track warehouse
ALTER TABLE stock_movements
    ADD COLUMN IF NOT EXISTS warehouse_id INT REFERENCES warehouses(id);

UPDATE stock_movements
SET warehouse_id = (SELECT id FROM warehouses WHERE code = 'WH-MAIN')
WHERE warehouse_id IS NULL;

ALTER TABLE stock_movements
    ALTER COLUMN warehouse_id SET NOT NULL;

-- Goods receipts: track destination warehouse & prevent duplicate GR per PO
ALTER TABLE goods_receipts
    ADD COLUMN IF NOT EXISTS warehouse_id INT REFERENCES warehouses(id);

UPDATE goods_receipts
SET warehouse_id = (SELECT id FROM warehouses WHERE code = 'WH-MAIN')
WHERE warehouse_id IS NULL;

ALTER TABLE goods_receipts
    ALTER COLUMN warehouse_id SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'uq_goods_receipts_po_id'
    ) THEN
        ALTER TABLE goods_receipts
            ADD CONSTRAINT uq_goods_receipts_po_id UNIQUE (po_id);
    END IF;
END $$;

-- Sales orders: track source warehouse
ALTER TABLE sales_orders
    ADD COLUMN IF NOT EXISTS warehouse_id INT REFERENCES warehouses(id);

UPDATE sales_orders
SET warehouse_id = (SELECT id FROM warehouses WHERE code = 'WH-MAIN')
WHERE warehouse_id IS NULL;

ALTER TABLE sales_orders
    ALTER COLUMN warehouse_id SET NOT NULL;

-- Indexes
CREATE INDEX IF NOT EXISTS idx_inventory_warehouse ON inventory(warehouse_id);
CREATE INDEX IF NOT EXISTS idx_sm_warehouse ON stock_movements(warehouse_id);
CREATE INDEX IF NOT EXISTS idx_gr_warehouse ON goods_receipts(warehouse_id);
CREATE INDEX IF NOT EXISTS idx_so_warehouse ON sales_orders(warehouse_id);
