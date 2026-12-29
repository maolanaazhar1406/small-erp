-- ============================================================
-- PURCHASE RETURNS & SALES RETURNS
-- ============================================================

-- Allow AP/AR amount to reach 0 when a full return is processed on an unpaid order
ALTER TABLE accounts_payable DROP CONSTRAINT IF EXISTS chk_ap_amount;
ALTER TABLE accounts_payable ADD CONSTRAINT chk_ap_amount CHECK (amount >= 0);

ALTER TABLE accounts_receivable DROP CONSTRAINT IF EXISTS chk_ar_amount;
ALTER TABLE accounts_receivable ADD CONSTRAINT chk_ar_amount CHECK (amount >= 0);

CREATE TABLE IF NOT EXISTS purchase_returns (
    id SERIAL PRIMARY KEY,
    pr_number VARCHAR(50) NOT NULL UNIQUE,
    po_id INT NOT NULL REFERENCES purchase_orders(id),
    warehouse_id INT NOT NULL REFERENCES warehouses(id),
    return_date DATE NOT NULL,
    subtotal DECIMAL(15, 2) NOT NULL DEFAULT 0,
    tax_rate DECIMAL(5, 2) NOT NULL DEFAULT 0,
    tax_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    total_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    notes TEXT,
    created_by INT REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS purchase_return_items (
    id SERIAL PRIMARY KEY,
    pr_id INT NOT NULL REFERENCES purchase_returns(id) ON DELETE CASCADE,
    po_item_id INT NOT NULL REFERENCES purchase_order_items(id),
    product_id INT NOT NULL REFERENCES products(id),
    quantity_returned DECIMAL(15, 2) NOT NULL,
    unit_price DECIMAL(15, 2) NOT NULL,
    total_price DECIMAL(15, 2) NOT NULL,
    CONSTRAINT chk_pri_quantity CHECK (quantity_returned > 0),
    CONSTRAINT chk_pri_unit_price CHECK (unit_price >= 0)
);

CREATE TABLE IF NOT EXISTS sales_returns (
    id SERIAL PRIMARY KEY,
    sr_number VARCHAR(50) NOT NULL UNIQUE,
    so_id INT NOT NULL REFERENCES sales_orders(id),
    warehouse_id INT NOT NULL REFERENCES warehouses(id),
    return_date DATE NOT NULL,
    subtotal DECIMAL(15, 2) NOT NULL DEFAULT 0,
    tax_rate DECIMAL(5, 2) NOT NULL DEFAULT 0,
    tax_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    total_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    notes TEXT,
    created_by INT REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sales_return_items (
    id SERIAL PRIMARY KEY,
    sr_id INT NOT NULL REFERENCES sales_returns(id) ON DELETE CASCADE,
    so_item_id INT NOT NULL REFERENCES sales_order_items(id),
    product_id INT NOT NULL REFERENCES products(id),
    quantity_returned DECIMAL(15, 2) NOT NULL,
    unit_price DECIMAL(15, 2) NOT NULL,
    total_price DECIMAL(15, 2) NOT NULL,
    CONSTRAINT chk_sri_quantity CHECK (quantity_returned > 0),
    CONSTRAINT chk_sri_unit_price CHECK (unit_price >= 0)
);

CREATE INDEX IF NOT EXISTS idx_pr_po ON purchase_returns(po_id);
CREATE INDEX IF NOT EXISTS idx_pr_warehouse ON purchase_returns(warehouse_id);
CREATE INDEX IF NOT EXISTS idx_pri_pr ON purchase_return_items(pr_id);
CREATE INDEX IF NOT EXISTS idx_sr_so ON sales_returns(so_id);
CREATE INDEX IF NOT EXISTS idx_sr_warehouse ON sales_returns(warehouse_id);
CREATE INDEX IF NOT EXISTS idx_sri_sr ON sales_return_items(sr_id);
