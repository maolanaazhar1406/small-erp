DROP INDEX IF EXISTS idx_so_tax;
DROP INDEX IF EXISTS idx_po_tax;
DROP INDEX IF EXISTS idx_tax_rates_effective;

ALTER TABLE sales_orders
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS subtotal,
    DROP COLUMN IF EXISTS tax_rate,
    DROP COLUMN IF EXISTS tax_id;

ALTER TABLE goods_receipts
    DROP COLUMN IF EXISTS total_amount,
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS subtotal;

ALTER TABLE purchase_orders
    DROP COLUMN IF EXISTS tax_amount,
    DROP COLUMN IF EXISTS subtotal,
    DROP COLUMN IF EXISTS tax_rate,
    DROP COLUMN IF EXISTS tax_id;

DROP TABLE IF EXISTS tax_rates;

DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE name = 'finance:delete');

DELETE FROM permissions WHERE name = 'finance:delete';

DELETE FROM chart_of_accounts WHERE code IN ('1400', '2200');
