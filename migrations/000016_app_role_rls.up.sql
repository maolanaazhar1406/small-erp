-- ============================================================
-- APPLICATION ROLE FOR RLS ENFORCEMENT
-- ============================================================
-- POSTGRES_USER (erp_user) biasanya superuser/BYPASSRLS sehingga
-- kebijakan RLS tidak berlaku untuk koneksi aplikasi. Aplikasi
-- menggunakan SET ROLE erp_app pada setiap koneksi (lihat
-- internal/database/database.go) agar RLS selalu ditegakkan.
-- Migrasi tetap berjalan sebagai owner/superuser.
-- ============================================================

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'erp_app') THEN
        EXECUTE 'CREATE ROLE erp_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOBYPASSRLS';
    ELSE
        EXECUTE 'ALTER ROLE erp_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOBYPASSRLS';
    END IF;
END $$;

DO $$
BEGIN
    BEGIN
        EXECUTE format('GRANT erp_app TO %I', current_user);
    EXCEPTION WHEN insufficient_privilege THEN
        -- Jika executor bukan superuser/CREATEROLE, asumsikan membership sudah diatur DBA.
        RAISE NOTICE 'Could not grant erp_app to %: %', current_user, SQLERRM;
    END;
END $$;

GRANT USAGE ON SCHEMA erp, public TO erp_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA erp TO erp_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA erp TO erp_app;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA erp TO erp_app;

ALTER DEFAULT PRIVILEGES IN SCHEMA erp
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO erp_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA erp
    GRANT USAGE, SELECT ON SEQUENCES TO erp_app;

GRANT USAGE ON SCHEMA hr TO erp_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA hr TO erp_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA hr TO erp_app;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA hr TO erp_app;

ALTER DEFAULT PRIVILEGES IN SCHEMA hr
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO erp_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA hr
    GRANT USAGE, SELECT ON SEQUENCES TO erp_app;
