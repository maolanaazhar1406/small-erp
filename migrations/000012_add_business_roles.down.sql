DELETE FROM users WHERE username IN ('finance','scm','sales','hr');

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE name IN ('finance','scm','sales','hr'));

DELETE FROM roles WHERE name IN ('finance','scm','sales','hr');
