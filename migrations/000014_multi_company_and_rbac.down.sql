-- ============================================================
-- ROLLBACK: MULTI-COMPANY FOUNDATION + HRIS RBAC TAXONOMY
-- ============================================================

-- Restore unique constraints global.
ALTER TABLE erp.product_categories DROP CONSTRAINT IF EXISTS product_categories_company_name_key;
ALTER TABLE erp.product_categories ADD CONSTRAINT product_categories_name_key UNIQUE (name);

ALTER TABLE erp.units DROP CONSTRAINT IF EXISTS units_company_name_key;
ALTER TABLE erp.units DROP CONSTRAINT IF EXISTS units_company_abbreviation_key;
ALTER TABLE erp.units ADD CONSTRAINT units_name_key UNIQUE (name);
ALTER TABLE erp.units ADD CONSTRAINT units_abbreviation_key UNIQUE (abbreviation);

ALTER TABLE erp.products DROP CONSTRAINT IF EXISTS products_company_code_key;
ALTER TABLE erp.products ADD CONSTRAINT products_code_key UNIQUE (code);

ALTER TABLE erp.customers DROP CONSTRAINT IF EXISTS customers_company_code_key;
ALTER TABLE erp.customers ADD CONSTRAINT customers_code_key UNIQUE (code);

ALTER TABLE erp.suppliers DROP CONSTRAINT IF EXISTS suppliers_company_code_key;
ALTER TABLE erp.suppliers ADD CONSTRAINT suppliers_code_key UNIQUE (code);

ALTER TABLE erp.warehouses DROP CONSTRAINT IF EXISTS warehouses_company_code_key;
ALTER TABLE erp.warehouses ADD CONSTRAINT warehouses_code_key UNIQUE (code);

ALTER TABLE erp.tax_rates DROP CONSTRAINT IF EXISTS tax_rates_company_code_key;
ALTER TABLE erp.tax_rates ADD CONSTRAINT tax_rates_code_key UNIQUE (code);

ALTER TABLE erp.chart_of_accounts DROP CONSTRAINT IF EXISTS chart_of_accounts_company_code_key;
ALTER TABLE erp.chart_of_accounts ADD CONSTRAINT chart_of_accounts_code_key UNIQUE (code);

ALTER TABLE erp.purchase_orders DROP CONSTRAINT IF EXISTS purchase_orders_company_po_number_key;
ALTER TABLE erp.purchase_orders ADD CONSTRAINT purchase_orders_po_number_key UNIQUE (po_number);

ALTER TABLE erp.goods_receipts DROP CONSTRAINT IF EXISTS goods_receipts_company_gr_number_key;
ALTER TABLE erp.goods_receipts ADD CONSTRAINT goods_receipts_gr_number_key UNIQUE (gr_number);

ALTER TABLE erp.purchase_returns DROP CONSTRAINT IF EXISTS purchase_returns_company_pr_number_key;
ALTER TABLE erp.purchase_returns ADD CONSTRAINT purchase_returns_pr_number_key UNIQUE (pr_number);

ALTER TABLE erp.sales_orders DROP CONSTRAINT IF EXISTS sales_orders_company_so_number_key;
ALTER TABLE erp.sales_orders ADD CONSTRAINT sales_orders_so_number_key UNIQUE (so_number);

ALTER TABLE erp.sales_returns DROP CONSTRAINT IF EXISTS sales_returns_company_sr_number_key;
ALTER TABLE erp.sales_returns ADD CONSTRAINT sales_returns_sr_number_key UNIQUE (sr_number);

ALTER TABLE erp.return_refunds DROP CONSTRAINT IF EXISTS return_refunds_company_refund_number_key;
ALTER TABLE erp.return_refunds ADD CONSTRAINT return_refunds_refund_number_key UNIQUE (refund_number);

ALTER TABLE erp.journal_entries DROP CONSTRAINT IF EXISTS journal_entries_company_entry_number_key;
ALTER TABLE erp.journal_entries ADD CONSTRAINT journal_entries_entry_number_key UNIQUE (entry_number);

ALTER TABLE erp.payments DROP CONSTRAINT IF EXISTS payments_company_payment_number_key;
ALTER TABLE erp.payments ADD CONSTRAINT payments_payment_number_key UNIQUE (payment_number);

-- Remove RBAC additions.
DELETE FROM erp.role_permissions rp
USING erp.permissions p
WHERE rp.permission_id = p.id
  AND (p.name LIKE 'hr:%' OR p.name IN ('companies:read','companies:manage'));

DELETE FROM erp.permissions
WHERE name LIKE 'hr:%' OR name IN ('companies:read','companies:manage');

DELETE FROM erp.roles r
WHERE r.name = 'employee'
  AND NOT EXISTS (SELECT 1 FROM erp.users u WHERE u.role_id = r.id);

-- Restore legacy hr role permissions (migration 000012 state).
INSERT INTO erp.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM erp.roles r CROSS JOIN erp.permissions p
WHERE r.name = 'hr'
  AND p.name IN (
      'users:read','users:create','users:update','users:delete',
      'roles:read','roles:create','roles:update','roles:delete',
      'reports:read','audit:read'
  )
ON CONFLICT DO NOTHING;

ALTER TABLE erp.audit_logs
    DROP COLUMN IF EXISTS before_data,
    DROP COLUMN IF EXISTS after_data;

-- Remove company_id + RLS from business tables.
DO $$
DECLARE
    t TEXT;
    tables TEXT[] := ARRAY[
        'product_categories','units','products','customers','suppliers','warehouses','tax_rates',
        'purchase_orders','purchase_order_items','goods_receipts','goods_receipt_items',
        'purchase_returns','purchase_return_items',
        'inventory','stock_movements',
        'sales_orders','sales_order_items','sales_returns','sales_return_items','return_refunds',
        'chart_of_accounts','journal_entries','journal_entry_lines',
        'accounts_payable','accounts_receivable','payments','audit_logs'
    ];
BEGIN
    FOREACH t IN ARRAY tables LOOP
        EXECUTE format('DROP POLICY IF EXISTS company_isolation ON erp.%I', t);
        EXECUTE format('ALTER TABLE erp.%I DISABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE erp.%I NO FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('DROP INDEX IF EXISTS erp.%I', 'idx_' || t || '_company');
        EXECUTE format('ALTER TABLE erp.%I DROP CONSTRAINT IF EXISTS %I', t, t || '_company_fk');
        EXECUTE format('ALTER TABLE erp.%I DROP COLUMN IF EXISTS company_id', t);
    END LOOP;
END $$;

DROP TABLE IF EXISTS erp.user_companies;
DROP TABLE IF EXISTS erp.companies;
