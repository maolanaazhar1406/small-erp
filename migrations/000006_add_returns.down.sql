DROP INDEX IF EXISTS idx_sri_sr;
DROP INDEX IF EXISTS idx_sr_warehouse;
DROP INDEX IF EXISTS idx_sr_so;
DROP INDEX IF EXISTS idx_pri_pr;
DROP INDEX IF EXISTS idx_pr_warehouse;
DROP INDEX IF EXISTS idx_pr_po;

DROP TABLE IF EXISTS sales_return_items;
DROP TABLE IF EXISTS sales_returns;
DROP TABLE IF EXISTS purchase_return_items;
DROP TABLE IF EXISTS purchase_returns;

ALTER TABLE accounts_receivable DROP CONSTRAINT IF EXISTS chk_ar_amount;
ALTER TABLE accounts_receivable ADD CONSTRAINT chk_ar_amount CHECK (amount > 0);

ALTER TABLE accounts_payable DROP CONSTRAINT IF EXISTS chk_ap_amount;
ALTER TABLE accounts_payable ADD CONSTRAINT chk_ap_amount CHECK (amount > 0);
