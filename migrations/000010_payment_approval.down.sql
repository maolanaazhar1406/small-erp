DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE name = 'finance:approve');

DELETE FROM permissions WHERE name = 'finance:approve';

ALTER TABLE payments DROP CONSTRAINT IF EXISTS chk_pmt_status;
ALTER TABLE payments
    DROP COLUMN IF EXISTS approved_at,
    DROP COLUMN IF EXISTS approved_by,
    DROP COLUMN IF EXISTS status;
