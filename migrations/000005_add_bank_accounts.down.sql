DROP INDEX IF EXISTS idx_pmt_account;
ALTER TABLE payments DROP COLUMN IF EXISTS account_id;

DELETE FROM chart_of_accounts
WHERE code IN ('1110', '1120', '1130', '1140', '1150')
  AND id NOT IN (SELECT DISTINCT account_id FROM journal_entry_lines);
