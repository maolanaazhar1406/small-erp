-- ============================================================
-- BANK ACCOUNTS IN COA & PAYMENT ACCOUNT TRACKING
-- ============================================================

INSERT INTO chart_of_accounts (code, name, account_type) VALUES
    ('1110', 'Bank BCA', 'asset'),
    ('1120', 'Bank Mandiri', 'asset'),
    ('1130', 'Bank BRI', 'asset'),
    ('1140', 'Bank BNI', 'asset'),
    ('1150', 'Bank BSI', 'asset')
ON CONFLICT (code) DO NOTHING;

UPDATE chart_of_accounts
SET parent_id = (SELECT id FROM chart_of_accounts WHERE code = '1000')
WHERE code IN ('1110', '1120', '1130', '1140', '1150')
  AND parent_id IS NULL;

ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS account_id INT REFERENCES chart_of_accounts(id);

UPDATE payments
SET account_id = (SELECT id FROM chart_of_accounts WHERE code = '1100')
WHERE account_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_pmt_account ON payments(account_id);
