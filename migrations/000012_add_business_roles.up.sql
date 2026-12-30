-- Add business roles (Finance, SCM/Inventory, Sales/CRM, HR) and example users.

INSERT INTO roles (name, description) VALUES
    ('finance', 'Finance & Accounting - akses modul keuangan, laporan, dan audit'),
    ('scm', 'Supply Chain, Gudang & Pengadaan (SCM & Inventory) - akses pengadaan, gudang, stok, supplier, dan produk'),
    ('sales', 'Sales & CRM (Penjualan) - akses penjualan, pelanggan, CRM, dan laporan penjualan'),
    ('hr', 'Human Resources (HR & Payroll) - akses manajemen pengguna/role dan data SDM yang tersedia')
ON CONFLICT (name) DO NOTHING;

-- Finance & Accounting
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'finance'
  AND p.name IN (
    'finance:read','finance:create','finance:update','finance:delete','finance:approve',
    'reports:read','audit:read',
    'products:read','customers:read','suppliers:read',
    'purchases:read','sales:read','inventory:read'
  )
ON CONFLICT DO NOTHING;

-- Supply Chain, Gudang & Pengadaan (SCM & Inventory)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'scm'
  AND p.name IN (
    'products:read','products:create','products:update','products:delete',
    'suppliers:read','suppliers:create','suppliers:update','suppliers:delete',
    'purchases:read','purchases:create','purchases:update','purchases:delete','purchases:approve',
    'inventory:read','inventory:create','inventory:update','inventory:delete',
    'reports:read',
    'customers:read','sales:read'
  )
ON CONFLICT DO NOTHING;

-- Sales & CRM (Penjualan)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'sales'
  AND p.name IN (
    'customers:read','customers:create','customers:update','customers:delete',
    'sales:read','sales:create','sales:update','sales:delete','sales:approve',
    'products:read','inventory:read',
    'reports:read',
    'suppliers:read'
  )
ON CONFLICT DO NOTHING;

-- Human Resources (HR & Payroll)
-- Catatan: modul payroll/karyawan khusus belum ada; role ini diberi akses manajemen user/role.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE r.name = 'hr'
  AND p.name IN (
    'users:read','users:create','users:update','users:delete',
    'roles:read','roles:create','roles:update','roles:delete',
    'reports:read','audit:read'
  )
ON CONFLICT DO NOTHING;

-- Example users (passwords: finance123 / scm123 / sales123 / hr123)
INSERT INTO users (username, email, password_hash, full_name, role_id, is_active)
SELECT 'finance', 'finance@erp.local', '$2b$10$I/3jQ0Lmlmm3P7EhASZXreQJhXbIWn9k5js3XQ3RsQ07aZg9ilZR.', 'Finance & Accounting', r.id, TRUE
FROM roles r WHERE r.name = 'finance'
ON CONFLICT (username) DO NOTHING;

INSERT INTO users (username, email, password_hash, full_name, role_id, is_active)
SELECT 'scm', 'scm@erp.local', '$2b$10$MYVZEvKExEuIclxJrowZLuxaeiy9byEKx/j5zS/3pw1PLPEZ2QXLu', 'SCM & Inventory', r.id, TRUE
FROM roles r WHERE r.name = 'scm'
ON CONFLICT (username) DO NOTHING;

INSERT INTO users (username, email, password_hash, full_name, role_id, is_active)
SELECT 'sales', 'sales@erp.local', '$2b$10$qd1k1i04NHoAak3ahayDYOjYhoWc7fJyl0EosYNnLIkLuyZcRppV.', 'Sales & CRM', r.id, TRUE
FROM roles r WHERE r.name = 'sales'
ON CONFLICT (username) DO NOTHING;

INSERT INTO users (username, email, password_hash, full_name, role_id, is_active)
SELECT 'hr', 'hr@erp.local', '$2b$10$w/T73Y.bnjZa53zXBeHtw.H6b36DDD2Pp7oFQcdiLw3D.Sq4sdQzi', 'HR & Payroll', r.id, TRUE
FROM roles r WHERE r.name = 'hr'
ON CONFLICT (username) DO NOTHING;
