-- ============================================================
-- AUDIT LOGS & RBAC GAPS (DELETE & APPROVAL PERMISSIONS)
-- ============================================================

-- Numbered migration so Compose/CI always provisions audit logging.
CREATE TABLE IF NOT EXISTS audit_logs (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT,
    username    VARCHAR(100),
    method      VARCHAR(10) NOT NULL,
    path        TEXT NOT NULL,
    resource    VARCHAR(50),
    record_id   BIGINT,
    status_code INT NOT NULL,
    ip          VARCHAR(64),
    request     TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_created  ON audit_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_resource ON audit_logs (resource);

-- Backfill journal reference_id for payments created before the fix.
UPDATE journal_entries je
SET reference_id = p.id
FROM payments p
WHERE je.reference_type = 'payment'
  AND COALESCE(je.reference_id, 0) = 0
  AND je.entry_number = 'JE-PMT-' || p.payment_number;

-- Missing delete permissions for transactional modules.
INSERT INTO permissions (name, description) VALUES
    ('purchases:delete', 'Delete purchase orders, goods receipts, and purchase returns'),
    ('sales:delete', 'Delete sales orders and sales returns')
ON CONFLICT (name) DO NOTHING;

-- Dedicated permissions for return approval workflow.
INSERT INTO permissions (name, description) VALUES
    ('purchases:approve', 'Approve or reject purchase returns'),
    ('sales:approve', 'Approve or reject sales returns')
ON CONFLICT (name) DO NOTHING;

-- Audit log viewer permission (admin only).
INSERT INTO permissions (name, description) VALUES
    ('audit:read', 'View audit logs')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
CROSS JOIN permissions p
WHERE (
        r.name IN ('admin', 'manager')
        AND p.name IN ('purchases:delete', 'sales:delete', 'purchases:approve', 'sales:approve')
    )
    OR (r.name = 'admin' AND p.name = 'audit:read')
ON CONFLICT DO NOTHING;
