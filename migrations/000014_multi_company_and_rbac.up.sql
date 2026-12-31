-- ============================================================
-- MULTI-COMPANY FOUNDATION + HRIS RBAC TAXONOMY
-- ============================================================
-- Semua tabel bisnis ERP mendapat company_id dan dilindungi RLS.
-- Aplikasi mengeset app.current_company_id per koneksi melalui hook
-- pgxpool (lihat internal/database/database.go). Default 1 menjaga
-- kompatibilitas query existing dan data lama.
-- ============================================================

CREATE TABLE IF NOT EXISTS erp.companies (
    id          SERIAL PRIMARY KEY,
    code        VARCHAR(50) NOT NULL UNIQUE,
    name        VARCHAR(200) NOT NULL,
    legal_name  VARCHAR(255),
    npwp        VARCHAR(30),
    address     TEXT,
    phone       VARCHAR(50),
    email       VARCHAR(100),
    timezone    VARCHAR(50) NOT NULL DEFAULT 'Asia/Jakarta',
    currency    VARCHAR(3) NOT NULL DEFAULT 'IDR',
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO erp.companies (code, name, legal_name, timezone, currency)
VALUES ('DEFAULT', 'Default Company', 'Default Company', 'Asia/Jakarta', 'IDR')
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS erp.user_companies (
    user_id     INT NOT NULL REFERENCES erp.users(id) ON DELETE CASCADE,
    company_id  INT NOT NULL REFERENCES erp.companies(id) ON DELETE CASCADE,
    role_id     INT NOT NULL REFERENCES erp.roles(id),
    is_default  BOOLEAN NOT NULL DEFAULT FALSE,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, company_id)
);

CREATE INDEX IF NOT EXISTS idx_user_companies_company ON erp.user_companies(company_id);

-- Backfill: semua user existing menjadi anggota default company dengan role lamanya.
INSERT INTO erp.user_companies (user_id, company_id, role_id, is_default, is_active)
SELECT u.id, c.id, u.role_id, TRUE, TRUE
FROM erp.users u
CROSS JOIN erp.companies c
WHERE c.code = 'DEFAULT'
ON CONFLICT (user_id, company_id) DO NOTHING;

-- ------------------------------------------------------------
-- company_id pada seluruh tabel bisnis ERP + RLS
-- ------------------------------------------------------------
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
        EXECUTE format('ALTER TABLE erp.%I ADD COLUMN IF NOT EXISTS company_id INT', t);
        EXECUTE format('UPDATE erp.%I SET company_id = (SELECT id FROM erp.companies WHERE code = ''DEFAULT'') WHERE company_id IS NULL', t);
        EXECUTE format('ALTER TABLE erp.%I ALTER COLUMN company_id SET NOT NULL', t);
        EXECUTE format(
            'ALTER TABLE erp.%I ALTER COLUMN company_id SET DEFAULT COALESCE(NULLIF(current_setting(''app.current_company_id'', true), '''')::int, 1)',
            t
        );

        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint
            WHERE conname = t || '_company_fk' AND connamespace = 'erp'::regnamespace
        ) THEN
            EXECUTE format(
                'ALTER TABLE erp.%I ADD CONSTRAINT %I FOREIGN KEY (company_id) REFERENCES erp.companies(id)',
                t, t || '_company_fk'
            );
        END IF;

        EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON erp.%I (company_id)', 'idx_' || t || '_company', t);

        EXECUTE format('ALTER TABLE erp.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE erp.%I FORCE ROW LEVEL SECURITY', t);

        IF NOT EXISTS (
            SELECT 1 FROM pg_policies
            WHERE schemaname = 'erp' AND tablename = t AND policyname = 'company_isolation'
        ) THEN
            EXECUTE format(
                'CREATE POLICY company_isolation ON erp.%I '
                'USING (company_id = COALESCE(NULLIF(current_setting(''app.current_company_id'', true), '''')::int, 1)) '
                'WITH CHECK (company_id = COALESCE(NULLIF(current_setting(''app.current_company_id'', true), '''')::int, 1))',
                t
            );
        END IF;
    END LOOP;
END $$;

ALTER TABLE erp.audit_logs
    ADD COLUMN IF NOT EXISTS before_data JSONB,
    ADD COLUMN IF NOT EXISTS after_data JSONB;

-- ------------------------------------------------------------
-- Unik per company (kode master & nomor dokumen)
-- ------------------------------------------------------------
ALTER TABLE erp.product_categories DROP CONSTRAINT IF EXISTS product_categories_name_key;
ALTER TABLE erp.product_categories ADD CONSTRAINT product_categories_company_name_key UNIQUE (company_id, name);

ALTER TABLE erp.units DROP CONSTRAINT IF EXISTS units_name_key;
ALTER TABLE erp.units DROP CONSTRAINT IF EXISTS units_abbreviation_key;
ALTER TABLE erp.units ADD CONSTRAINT units_company_name_key UNIQUE (company_id, name);
ALTER TABLE erp.units ADD CONSTRAINT units_company_abbreviation_key UNIQUE (company_id, abbreviation);

ALTER TABLE erp.products DROP CONSTRAINT IF EXISTS products_code_key;
ALTER TABLE erp.products ADD CONSTRAINT products_company_code_key UNIQUE (company_id, code);

ALTER TABLE erp.customers DROP CONSTRAINT IF EXISTS customers_code_key;
ALTER TABLE erp.customers ADD CONSTRAINT customers_company_code_key UNIQUE (company_id, code);

ALTER TABLE erp.suppliers DROP CONSTRAINT IF EXISTS suppliers_code_key;
ALTER TABLE erp.suppliers ADD CONSTRAINT suppliers_company_code_key UNIQUE (company_id, code);

ALTER TABLE erp.warehouses DROP CONSTRAINT IF EXISTS warehouses_code_key;
ALTER TABLE erp.warehouses ADD CONSTRAINT warehouses_company_code_key UNIQUE (company_id, code);

ALTER TABLE erp.tax_rates DROP CONSTRAINT IF EXISTS tax_rates_code_key;
ALTER TABLE erp.tax_rates ADD CONSTRAINT tax_rates_company_code_key UNIQUE (company_id, code);

ALTER TABLE erp.chart_of_accounts DROP CONSTRAINT IF EXISTS chart_of_accounts_code_key;
ALTER TABLE erp.chart_of_accounts ADD CONSTRAINT chart_of_accounts_company_code_key UNIQUE (company_id, code);

ALTER TABLE erp.purchase_orders DROP CONSTRAINT IF EXISTS purchase_orders_po_number_key;
ALTER TABLE erp.purchase_orders ADD CONSTRAINT purchase_orders_company_po_number_key UNIQUE (company_id, po_number);

ALTER TABLE erp.goods_receipts DROP CONSTRAINT IF EXISTS goods_receipts_gr_number_key;
ALTER TABLE erp.goods_receipts ADD CONSTRAINT goods_receipts_company_gr_number_key UNIQUE (company_id, gr_number);

ALTER TABLE erp.purchase_returns DROP CONSTRAINT IF EXISTS purchase_returns_pr_number_key;
ALTER TABLE erp.purchase_returns ADD CONSTRAINT purchase_returns_company_pr_number_key UNIQUE (company_id, pr_number);

ALTER TABLE erp.sales_orders DROP CONSTRAINT IF EXISTS sales_orders_so_number_key;
ALTER TABLE erp.sales_orders ADD CONSTRAINT sales_orders_company_so_number_key UNIQUE (company_id, so_number);

ALTER TABLE erp.sales_returns DROP CONSTRAINT IF EXISTS sales_returns_sr_number_key;
ALTER TABLE erp.sales_returns ADD CONSTRAINT sales_returns_company_sr_number_key UNIQUE (company_id, sr_number);

ALTER TABLE erp.return_refunds DROP CONSTRAINT IF EXISTS return_refunds_refund_number_key;
ALTER TABLE erp.return_refunds ADD CONSTRAINT return_refunds_company_refund_number_key UNIQUE (company_id, refund_number);

ALTER TABLE erp.journal_entries DROP CONSTRAINT IF EXISTS journal_entries_entry_number_key;
ALTER TABLE erp.journal_entries ADD CONSTRAINT journal_entries_company_entry_number_key UNIQUE (company_id, entry_number);

ALTER TABLE erp.payments DROP CONSTRAINT IF EXISTS payments_payment_number_key;
ALTER TABLE erp.payments ADD CONSTRAINT payments_company_payment_number_key UNIQUE (company_id, payment_number);

-- ------------------------------------------------------------
-- PERMISSION TAXONOMY HRIS + ROLE MAPPING
-- ------------------------------------------------------------
INSERT INTO erp.permissions (name, description) VALUES
    ('companies:read', 'View companies accessible to the user'),
    ('companies:manage', 'Create and update companies and memberships'),
    ('hr:employees:read', 'View employee master data'),
    ('hr:employees:create', 'Create employee master data'),
    ('hr:employees:update', 'Update employee master data'),
    ('hr:employees:delete', 'Delete or terminate employee master data'),
    ('hr:organization:read', 'View HR organization data'),
    ('hr:organization:manage', 'Manage HR organization, shifts, and configuration'),
    ('hr:attendance:read', 'View attendance timesheets'),
    ('hr:attendance:manage', 'Finalize or correct attendance timesheets'),
    ('hr:leave:read', 'View leave requests and balances'),
    ('hr:leave:manage', 'Manage leave types and policies'),
    ('hr:leave:approve', 'Approve or reject leave requests'),
    ('hr:payroll:read', 'View payroll runs and payslips'),
    ('hr:payroll:manage', 'Create and calculate payroll runs'),
    ('hr:payroll:approve', 'Approve and disburse payroll runs'),
    ('hr:reports:read', 'View HR reports')
ON CONFLICT (name) DO NOTHING;

INSERT INTO erp.roles (name, description)
VALUES ('employee', 'Employee Self-Service (web) for any ERP employee')
ON CONFLICT (name) DO NOTHING;

-- Role hr lama berbahaya: bisa membuat/mengubah user & role (privilege escalation).
DELETE FROM erp.role_permissions rp
USING erp.roles r, erp.permissions p
WHERE rp.role_id = r.id AND rp.permission_id = p.id
  AND r.name = 'hr'
  AND p.name IN (
      'users:read','users:create','users:update','users:delete',
      'roles:read','roles:create','roles:update','roles:delete'
  );

-- Admin: seluruh permission termasuk modul HR.
INSERT INTO erp.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM erp.roles r CROSS JOIN erp.permissions p
WHERE r.name = 'admin'
ON CONFLICT DO NOTHING;

-- Manager: baca master HR + approval cuti + attendance management.
INSERT INTO erp.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM erp.roles r CROSS JOIN erp.permissions p
WHERE r.name = 'manager'
  AND p.name IN (
      'companies:read','hr:employees:read','hr:organization:read',
      'hr:attendance:read','hr:attendance:manage',
      'hr:leave:read','hr:leave:approve'
  )
ON CONFLICT DO NOTHING;

-- HR: modul HR fungsional, tanpa hak manajemen user/role.
INSERT INTO erp.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM erp.roles r CROSS JOIN erp.permissions p
WHERE r.name = 'hr'
  AND p.name IN (
      'companies:read',
      'hr:employees:read','hr:employees:create','hr:employees:update','hr:employees:delete',
      'hr:organization:read','hr:organization:manage',
      'hr:attendance:read','hr:attendance:manage',
      'hr:leave:read','hr:leave:manage','hr:leave:approve',
      'hr:payroll:read','hr:payroll:manage','hr:payroll:approve',
      'hr:reports:read',
      'reports:read','audit:read'
  )
ON CONFLICT DO NOTHING;

-- Finance: akses payroll view/approve + data karyawan read-only untuk payroll.
INSERT INTO erp.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM erp.roles r CROSS JOIN erp.permissions p
WHERE r.name = 'finance'
  AND p.name IN (
      'companies:read','hr:employees:read','hr:payroll:read','hr:payroll:approve','hr:reports:read'
  )
ON CONFLICT DO NOTHING;

-- Role ERP lain tetap mendapat akses company read; ESS tersedia untuk semua user terautentikasi.
INSERT INTO erp.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM erp.roles r CROSS JOIN erp.permissions p
WHERE r.name IN ('scm','sales','staff','employee')
  AND p.name = 'companies:read'
ON CONFLICT DO NOTHING;
