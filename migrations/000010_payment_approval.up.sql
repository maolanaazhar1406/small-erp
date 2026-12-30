-- Payment approval workflow.
-- Payments start as pending; financial effects (AP/AR update + journal entry)
-- are applied only when approved. Approved payments cannot be deleted.

ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS status VARCHAR(20) NOT NULL DEFAULT 'pending',
    ADD COLUMN IF NOT EXISTS approved_by INT REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS approved_at TIMESTAMPTZ;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'chk_pmt_status') THEN
        ALTER TABLE payments
            ADD CONSTRAINT chk_pmt_status CHECK (status IN ('pending', 'approved'));
    END IF;
END $$;

-- Existing payments already affected AP/AR and journals, so mark them approved.
UPDATE payments
SET status = 'approved',
    approved_at = COALESCE(approved_at, created_at)
WHERE status = 'pending';

INSERT INTO permissions (name, description) VALUES
    ('finance:approve', 'Approve payments')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE r.name IN ('admin', 'manager')
  AND p.name = 'finance:approve'
ON CONFLICT DO NOTHING;
