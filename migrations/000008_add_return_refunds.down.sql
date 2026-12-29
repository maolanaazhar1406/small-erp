DROP INDEX IF EXISTS idx_sr_refund_status;
DROP INDEX IF EXISTS idx_pr_refund_status;
DROP INDEX IF EXISTS idx_rr_date;
DROP INDEX IF EXISTS idx_rr_type_ref;

DROP TABLE IF EXISTS return_refunds;

ALTER TABLE sales_returns DROP CONSTRAINT IF EXISTS chk_sr_refund_status;
ALTER TABLE sales_returns
    DROP COLUMN IF EXISTS refund_status,
    DROP COLUMN IF EXISTS refunded_amount,
    DROP COLUMN IF EXISTS refund_amount;

ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS chk_pr_refund_status;
ALTER TABLE purchase_returns
    DROP COLUMN IF EXISTS refund_status,
    DROP COLUMN IF EXISTS refunded_amount,
    DROP COLUMN IF EXISTS refund_amount;

DELETE FROM chart_of_accounts
WHERE code IN ('1210', '2110')
  AND id NOT IN (SELECT DISTINCT account_id FROM journal_entry_lines);
