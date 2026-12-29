-- ============================================================
-- RETURN REFUNDS (SEPARATE REFUND WORKFLOW & COA ACCOUNTS)
-- ============================================================

-- Add dedicated COA accounts for pending return refunds so AP/AR tables stay exact
INSERT INTO chart_of_accounts (code, name, account_type) VALUES
    ('1210', 'Piutang Retur Pembelian', 'asset'),
    ('2110', 'Hutang Retur Penjualan', 'liability')
ON CONFLICT (code) DO NOTHING;

UPDATE chart_of_accounts
SET parent_id = (SELECT id FROM chart_of_accounts WHERE code = '1000')
WHERE code = '1210' AND parent_id IS NULL;

UPDATE chart_of_accounts
SET parent_id = (SELECT id FROM chart_of_accounts WHERE code = '2000')
WHERE code = '2110' AND parent_id IS NULL;

-- Track refundable amount and settlement status on purchase_returns
ALTER TABLE purchase_returns
    ADD COLUMN IF NOT EXISTS refund_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS refunded_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS refund_status VARCHAR(20) NOT NULL DEFAULT 'none';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_pr_refund_status') THEN
        ALTER TABLE purchase_returns
            ADD CONSTRAINT chk_pr_refund_status CHECK (refund_status IN ('none', 'unpaid', 'partial', 'paid'));
    END IF;
END $$;

-- Track refundable amount and settlement status on sales_returns
ALTER TABLE sales_returns
    ADD COLUMN IF NOT EXISTS refund_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS refunded_amount DECIMAL(15, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS refund_status VARCHAR(20) NOT NULL DEFAULT 'none';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_sr_refund_status') THEN
        ALTER TABLE sales_returns
            ADD CONSTRAINT chk_sr_refund_status CHECK (refund_status IN ('none', 'unpaid', 'partial', 'paid'));
    END IF;
END $$;

-- Dedicated table for return refund disbursements/receipts
CREATE TABLE IF NOT EXISTS return_refunds (
    id SERIAL PRIMARY KEY,
    refund_number VARCHAR(50) NOT NULL UNIQUE,
    return_type VARCHAR(30) NOT NULL,
    reference_id INT NOT NULL,
    account_id INT NOT NULL REFERENCES chart_of_accounts(id),
    amount DECIMAL(15, 2) NOT NULL,
    refund_date DATE NOT NULL,
    refund_method VARCHAR(50) NOT NULL DEFAULT 'bank_transfer',
    notes TEXT,
    created_by INT REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    CONSTRAINT chk_rr_type CHECK (return_type IN ('purchase_return', 'sales_return')),
    CONSTRAINT chk_rr_amount CHECK (amount > 0)
);

CREATE INDEX IF NOT EXISTS idx_rr_type_ref ON return_refunds(return_type, reference_id);
CREATE INDEX IF NOT EXISTS idx_rr_date ON return_refunds(refund_date);
CREATE INDEX IF NOT EXISTS idx_pr_refund_status ON purchase_returns(refund_status);
CREATE INDEX IF NOT EXISTS idx_sr_refund_status ON sales_returns(refund_status);
