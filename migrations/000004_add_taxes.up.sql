-- ============================================================
-- DYNAMIC TAX RATES & TAX ACCOUNTING (INPUT / OUTPUT VAT)
-- ============================================================

-- 1. Add Input Tax (Asset) and Output Tax (Liability) to Chart of Accounts
INSERT INTO chart_of_accounts (code, name, account_type) VALUES
    ('1400', 'Input Tax (PPN Masukan)', 'asset'),
    ('2200', 'Output Tax (PPN Keluaran)', 'liability')
ON CONFLICT (code) DO NOTHING;

UPDATE chart_of_accounts
SET parent_id = (SELECT id FROM chart_of_accounts WHERE code = '1000')
WHERE code = '1400' AND parent_id IS NULL;

UPDATE chart_of_accounts
SET parent_id = (SELECT id FROM chart_of_accounts WHERE code = '2000')
WHERE code = '2200' AND parent_id IS NULL;

-- 2. Add finance:delete permission for managing tax rates
INSERT INTO permissions (name, description) VALUES
    ('finance:delete', 'Delete financial configurations such as tax rates')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.name IN ('admin', 'manager')
  AND p.name = 'finance:delete'
ON CONFLICT DO NOTHING;

-- 3. Create tax_rates table (supports annual / effective-date rate changes)
CREATE TABLE IF NOT EXISTS tax_rates (
    id SERIAL PRIMARY KEY,
    code VARCHAR(50) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    tax_type VARCHAR(20) NOT NULL DEFAULT 'both',
    rate DECIMAL(5, 2) NOT NULL DEFAULT 0,
    effective_from DATE NOT NULL,
    effective_to DATE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    CONSTRAINT chk_tax_type CHECK (tax_type IN ('both', 'purchase', 'sales')),
    CONSTRAINT chk_tax_rate CHECK (rate >= 0 AND rate <= 100),
    CONSTRAINT chk_tax_dates CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

-- Seed common Indonesian VAT schedules (editable and extendable per year)
INSERT INTO tax_rates (code, name, tax_type, rate, effective_from, effective_to, is_default, is_active) VALUES
    ('NON-PPN', 'Bebas Pajak (0%)', 'both', 0.00, '2020-01-01', NULL, FALSE, TRUE),
    ('PPN-11', 'PPN 11% (2022-2024)', 'both', 11.00, '2022-04-01', '2024-12-31', FALSE, TRUE),
    ('PPN-12', 'PPN 12% (2025+)', 'both', 12.00, '2025-01-01', NULL, TRUE, TRUE)
ON CONFLICT (code) DO NOTHING;

-- 4. Add tax columns to purchase_orders
ALTER TABLE purchase_orders
    ADD COLUMN IF NOT EXISTS tax_id INT REFERENCES tax_rates(id),
    ADD COLUMN IF NOT EXISTS tax_rate DECIMAL(5, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS subtotal DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tax_amount DECIMAL(15, 2) NOT NULL DEFAULT 0;

UPDATE purchase_orders
SET subtotal = total_amount
WHERE subtotal = 0 AND total_amount > 0;

-- 5. Add tax columns to goods_receipts
ALTER TABLE goods_receipts
    ADD COLUMN IF NOT EXISTS subtotal DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tax_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_amount DECIMAL(15, 2) NOT NULL DEFAULT 0;

UPDATE goods_receipts gr
SET subtotal = COALESCE((
        SELECT SUM(gri.quantity_received * poi.unit_price)
        FROM goods_receipt_items gri
        JOIN purchase_order_items poi ON poi.id = gri.po_item_id
        WHERE gri.gr_id = gr.id
    ), 0),
    total_amount = COALESCE((
        SELECT SUM(gri.quantity_received * poi.unit_price)
        FROM goods_receipt_items gri
        JOIN purchase_order_items poi ON poi.id = gri.po_item_id
        WHERE gri.gr_id = gr.id
    ), 0)
WHERE gr.total_amount = 0;

-- 6. Add tax columns to sales_orders
ALTER TABLE sales_orders
    ADD COLUMN IF NOT EXISTS tax_id INT REFERENCES tax_rates(id),
    ADD COLUMN IF NOT EXISTS tax_rate DECIMAL(5, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS subtotal DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tax_amount DECIMAL(15, 2) NOT NULL DEFAULT 0;

UPDATE sales_orders
SET subtotal = total_amount
WHERE subtotal = 0 AND total_amount > 0;

CREATE INDEX IF NOT EXISTS idx_tax_rates_effective ON tax_rates(effective_from, effective_to);
CREATE INDEX IF NOT EXISTS idx_po_tax ON purchase_orders(tax_id);
CREATE INDEX IF NOT EXISTS idx_so_tax ON sales_orders(tax_id);
