-- ============================================================
-- APPROVAL WORKFLOW FOR PURCHASE RETURNS & SALES RETURNS
-- ============================================================

ALTER TABLE purchase_returns
    ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'pending',
    ADD COLUMN IF NOT EXISTS approved_by INT REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS approved_at TIMESTAMP WITH TIME ZONE;

-- Existing rows created before approval existed already affected stock/journals
UPDATE purchase_returns SET status = 'approved' WHERE status = 'pending';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_pr_status'
    ) THEN
        ALTER TABLE purchase_returns
            ADD CONSTRAINT chk_pr_status CHECK (status IN ('pending', 'approved', 'rejected'));
    END IF;
END $$;

ALTER TABLE sales_returns
    ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'pending',
    ADD COLUMN IF NOT EXISTS approved_by INT REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS approved_at TIMESTAMP WITH TIME ZONE;

UPDATE sales_returns SET status = 'approved' WHERE status = 'pending';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_sr_status'
    ) THEN
        ALTER TABLE sales_returns
            ADD CONSTRAINT chk_sr_status CHECK (status IN ('pending', 'approved', 'rejected'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_pr_status ON purchase_returns(status);
CREATE INDEX IF NOT EXISTS idx_sr_status ON sales_returns(status);
