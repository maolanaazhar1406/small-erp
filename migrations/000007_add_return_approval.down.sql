DROP INDEX IF EXISTS idx_sr_status;
DROP INDEX IF EXISTS idx_pr_status;

ALTER TABLE sales_returns DROP CONSTRAINT IF EXISTS chk_sr_status;
ALTER TABLE sales_returns
    DROP COLUMN IF EXISTS approved_at,
    DROP COLUMN IF EXISTS approved_by,
    DROP COLUMN IF EXISTS status;

ALTER TABLE purchase_returns DROP CONSTRAINT IF EXISTS chk_pr_status;
ALTER TABLE purchase_returns
    DROP COLUMN IF EXISTS approved_at,
    DROP COLUMN IF EXISTS approved_by,
    DROP COLUMN IF EXISTS status;
