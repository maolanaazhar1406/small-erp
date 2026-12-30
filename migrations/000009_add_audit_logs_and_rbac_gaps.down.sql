DELETE FROM role_permissions
WHERE permission_id IN (
    SELECT id FROM permissions
    WHERE name IN ('purchases:delete', 'sales:delete', 'purchases:approve', 'sales:approve', 'audit:read')
);

DELETE FROM permissions
WHERE name IN ('purchases:delete', 'sales:delete', 'purchases:approve', 'sales:approve', 'audit:read');

DROP TABLE IF EXISTS audit_logs;
