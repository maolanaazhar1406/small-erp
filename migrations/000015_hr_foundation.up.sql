-- ============================================================
-- HRIS FOUNDATION (schema hr)
-- ============================================================
-- Semua tabel HR ber-company_id dan dilindungi RLS seperti tabel ERP.
-- Query aplikasi wajib memakai prefix hr. secara eksplisit.
-- Seed default company (id dari companies.code = 'DEFAULT') agar
-- seluruh role ERP yang sudah ada langsung memiliki worker untuk ESS.
-- ============================================================

CREATE SCHEMA IF NOT EXISTS hr;
SELECT set_config('app.current_company_id', '1', true);

-- ------------------------------------------------------------
-- CORE HR / ORGANIZATION
-- ------------------------------------------------------------
CREATE TABLE hr.departments (
    id          BIGSERIAL PRIMARY KEY,
    company_id  INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    parent_id   BIGINT REFERENCES hr.departments(id) ON DELETE SET NULL,
    code        VARCHAR(50) NOT NULL,
    name        VARCHAR(200) NOT NULL,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code)
);

CREATE TABLE hr.jobs (
    id          BIGSERIAL PRIMARY KEY,
    company_id  INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    title       VARCHAR(200) NOT NULL,
    job_level   INT NOT NULL DEFAULT 1,
    grade       VARCHAR(50),
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE hr.locations (
    id          BIGSERIAL PRIMARY KEY,
    company_id  INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    name        VARCHAR(200) NOT NULL,
    address     TEXT,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE hr.workers (
    id                BIGSERIAL PRIMARY KEY,
    company_id        INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    user_id           INT REFERENCES erp.users(id) ON DELETE SET NULL,
    worker_no         VARCHAR(50) NOT NULL,
    full_name         VARCHAR(200) NOT NULL,
    nik               VARCHAR(32),
    npwp              VARCHAR(32),
    tax_status        VARCHAR(10) NOT NULL DEFAULT 'TK/0',
    contact           VARCHAR(100),
    address           TEXT,
    bank_name         VARCHAR(100),
    bank_account      VARCHAR(50),
    bank_account_name VARCHAR(200),
    join_date         DATE NOT NULL DEFAULT CURRENT_DATE,
    exit_date         DATE,
    status            VARCHAR(20) NOT NULL DEFAULT 'active'
                      CHECK (status IN ('pre_hire','active','inactive','terminated')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, worker_no),
    UNIQUE (company_id, user_id),
    CHECK (exit_date IS NULL OR exit_date >= join_date)
);

CREATE TABLE hr.assignments (
    id               BIGSERIAL PRIMARY KEY,
    company_id       INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    worker_id        BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE CASCADE,
    department_id    BIGINT REFERENCES hr.departments(id) ON DELETE SET NULL,
    job_id           BIGINT REFERENCES hr.jobs(id) ON DELETE SET NULL,
    manager_id       BIGINT REFERENCES hr.workers(id) ON DELETE SET NULL,
    location_id      BIGINT REFERENCES hr.locations(id) ON DELETE SET NULL,
    employment_type  VARCHAR(30) NOT NULL DEFAULT 'permanent',
    start_date       DATE NOT NULL,
    end_date         DATE,
    is_primary       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE INDEX idx_assignments_worker ON hr.assignments(company_id, worker_id, start_date, end_date);
CREATE INDEX idx_assignments_department ON hr.assignments(company_id, department_id);
CREATE INDEX idx_workers_status ON hr.workers(company_id, status);
CREATE INDEX idx_workers_user ON hr.workers(company_id, user_id);

-- ------------------------------------------------------------
-- ATTENDANCE (WEB-ONLY)
-- ------------------------------------------------------------
CREATE TABLE hr.shifts (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    name            VARCHAR(100) NOT NULL,
    start_time      TIME NOT NULL DEFAULT '08:00',
    end_time        TIME NOT NULL DEFAULT '17:00',
    cross_midnight  BOOLEAN NOT NULL DEFAULT FALSE,
    break_minutes   INT NOT NULL DEFAULT 60,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, name)
);

CREATE TABLE hr.schedules (
    id          BIGSERIAL PRIMARY KEY,
    company_id  INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    worker_id   BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE CASCADE,
    shift_id    BIGINT REFERENCES hr.shifts(id) ON DELETE SET NULL,
    work_date   DATE NOT NULL,
    is_day_off  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, worker_id, work_date)
);

CREATE TABLE hr.raw_time_events (
    id           BIGSERIAL PRIMARY KEY,
    company_id   INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    worker_id    BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE CASCADE,
    event_type   VARCHAR(20) NOT NULL CHECK (event_type IN ('clock_in','clock_out')),
    event_time   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    source       VARCHAR(20) NOT NULL DEFAULT 'web' CHECK (source IN ('web')),
    note         TEXT,
    raw_payload  JSONB,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_raw_time_events_worker ON hr.raw_time_events(company_id, worker_id, event_time DESC);

CREATE TABLE hr.timesheets (
    id                BIGSERIAL PRIMARY KEY,
    company_id        INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    worker_id         BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE CASCADE,
    work_date         DATE NOT NULL,
    clock_in          TIMESTAMPTZ,
    clock_out         TIMESTAMPTZ,
    worked_minutes    INT NOT NULL DEFAULT 0,
    late_minutes      INT NOT NULL DEFAULT 0,
    overtime_minutes  INT NOT NULL DEFAULT 0,
    status            VARCHAR(20) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','finalized')),
    finalized_at      TIMESTAMPTZ,
    finalized_by      INT REFERENCES erp.users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, worker_id, work_date)
);

CREATE INDEX idx_timesheets_company_date ON hr.timesheets(company_id, work_date);

-- ------------------------------------------------------------
-- LEAVE
-- ------------------------------------------------------------
CREATE TABLE hr.leave_types (
    id                   BIGSERIAL PRIMARY KEY,
    company_id           INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    code                 VARCHAR(50) NOT NULL,
    name                 VARCHAR(150) NOT NULL,
    is_paid              BOOLEAN NOT NULL DEFAULT TRUE,
    requires_attachment  BOOLEAN NOT NULL DEFAULT FALSE,
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code)
);

CREATE TABLE hr.leave_plans (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    leave_type_id   BIGINT NOT NULL REFERENCES hr.leave_types(id) ON DELETE CASCADE,
    effective_from  DATE NOT NULL,
    effective_to    DATE,
    accrual_amount  NUMERIC(6,2) NOT NULL DEFAULT 0,
    accrual_period  VARCHAR(20) NOT NULL DEFAULT 'yearly' CHECK (accrual_period IN ('monthly','yearly')),
    max_carryover   NUMERIC(6,2) NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Append-only: koreksi saldo melalui entri adjustment baru.
CREATE TABLE hr.leave_balance_ledger (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    worker_id       BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE CASCADE,
    leave_type_id   BIGINT NOT NULL REFERENCES hr.leave_types(id) ON DELETE RESTRICT,
    period_date     DATE NOT NULL,
    entry_type      VARCHAR(20) NOT NULL CHECK (entry_type IN ('accrual','taken','adjustment','encashment')),
    days            NUMERIC(6,2) NOT NULL,
    reference_type  VARCHAR(50),
    reference_id    BIGINT,
    note            TEXT,
    created_by      INT REFERENCES erp.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_leave_ledger_balance ON hr.leave_balance_ledger(company_id, worker_id, leave_type_id);

CREATE TABLE hr.leave_requests (
    id                BIGSERIAL PRIMARY KEY,
    company_id        INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    worker_id         BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE CASCADE,
    leave_type_id     BIGINT NOT NULL REFERENCES hr.leave_types(id) ON DELETE RESTRICT,
    start_date        DATE NOT NULL,
    end_date          DATE NOT NULL,
    days              NUMERIC(5,2) NOT NULL,
    half_day          BOOLEAN NOT NULL DEFAULT FALSE,
    reason            TEXT,
    status            VARCHAR(20) NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending','approved','rejected','cancelled')),
    approved_by       INT REFERENCES erp.users(id) ON DELETE SET NULL,
    approved_at       TIMESTAMPTZ,
    rejection_reason  TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (end_date >= start_date)
);

CREATE INDEX idx_leave_requests_worker ON hr.leave_requests(company_id, worker_id, start_date);

-- ------------------------------------------------------------
-- PAYROLL (MVP INDONESIA: PPh 21 tahunan disetahunkan + BPJS)
-- ------------------------------------------------------------
CREATE TABLE hr.pay_components (
    id                BIGSERIAL PRIMARY KEY,
    company_id        INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    code              VARCHAR(50) NOT NULL,
    name              VARCHAR(150) NOT NULL,
    component_type    VARCHAR(20) NOT NULL CHECK (component_type IN ('earning','deduction')),
    calculation_type  VARCHAR(30) NOT NULL DEFAULT 'fixed' CHECK (calculation_type IN ('fixed','percent_of_basic')),
    amount            NUMERIC(14,2) NOT NULL DEFAULT 0,
    percentage        NUMERIC(7,4) NOT NULL DEFAULT 0,
    taxable           BOOLEAN NOT NULL DEFAULT TRUE,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, code)
);

CREATE TABLE hr.employee_compensations (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    worker_id       BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE CASCADE,
    component_id    BIGINT NOT NULL REFERENCES hr.pay_components(id) ON DELETE CASCADE,
    amount          NUMERIC(14,2) NOT NULL DEFAULT 0,
    effective_from  DATE NOT NULL,
    effective_to    DATE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

CREATE INDEX idx_compensations_worker ON hr.employee_compensations(company_id, worker_id, effective_from);

CREATE TABLE hr.payroll_settings (
    id                                   BIGSERIAL PRIMARY KEY,
    company_id                           INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    effective_from                       DATE NOT NULL,
    effective_to                         DATE,
    ptkp_amounts                         JSONB NOT NULL DEFAULT '{}'::jsonb,
    bpjs_kesehatan_employee_rate         NUMERIC(7,4) NOT NULL DEFAULT 0.01,
    bpjs_kesehatan_employer_rate         NUMERIC(7,4) NOT NULL DEFAULT 0.04,
    bpjs_kesehatan_salary_cap            NUMERIC(14,2) NOT NULL DEFAULT 12000000,
    bpjs_jht_employee_rate               NUMERIC(7,4) NOT NULL DEFAULT 0.02,
    bpjs_jht_employer_rate               NUMERIC(7,4) NOT NULL DEFAULT 0.037,
    bpjs_jp_employee_rate                NUMERIC(7,4) NOT NULL DEFAULT 0.01,
    bpjs_jp_employer_rate                NUMERIC(7,4) NOT NULL DEFAULT 0.02,
    bpjs_jp_salary_cap                   NUMERIC(14,2) NOT NULL DEFAULT 10547400,
    biaya_jabatan_rate                   NUMERIC(7,4) NOT NULL DEFAULT 0.05,
    biaya_jabatan_max_annual             NUMERIC(14,2) NOT NULL DEFAULT 6000000,
    created_at                           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

CREATE TABLE hr.income_tax_brackets (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    effective_from  DATE NOT NULL,
    bracket_order   INT NOT NULL,
    lower_bound     NUMERIC(16,2) NOT NULL,
    upper_bound     NUMERIC(16,2),
    rate            NUMERIC(7,4) NOT NULL,
    UNIQUE (company_id, effective_from, bracket_order)
);

CREATE TABLE hr.payroll_runs (
    id                      BIGSERIAL PRIMARY KEY,
    company_id              INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    period                  VARCHAR(7) NOT NULL CHECK (period ~ '^[0-9]{4}-[0-9]{2}$'),
    status                  VARCHAR(20) NOT NULL DEFAULT 'draft'
                            CHECK (status IN ('draft','calculated','approved','paid','cancelled')),
    total_gross             NUMERIC(16,2) NOT NULL DEFAULT 0,
    total_deductions        NUMERIC(16,2) NOT NULL DEFAULT 0,
    total_tax               NUMERIC(16,2) NOT NULL DEFAULT 0,
    total_bpjs_employee     NUMERIC(16,2) NOT NULL DEFAULT 0,
    total_bpjs_employer     NUMERIC(16,2) NOT NULL DEFAULT 0,
    total_net               NUMERIC(16,2) NOT NULL DEFAULT 0,
    calculated_at           TIMESTAMPTZ,
    approved_by             INT REFERENCES erp.users(id) ON DELETE SET NULL,
    approved_at             TIMESTAMPTZ,
    paid_at                 TIMESTAMPTZ,
    disbursement_reference  VARCHAR(100),
    created_by              INT REFERENCES erp.users(id) ON DELETE SET NULL,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, period)
);

CREATE TABLE hr.payroll_items (
    id                BIGSERIAL PRIMARY KEY,
    company_id        INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    payroll_run_id    BIGINT NOT NULL REFERENCES hr.payroll_runs(id) ON DELETE CASCADE,
    worker_id         BIGINT NOT NULL REFERENCES hr.workers(id) ON DELETE RESTRICT,
    gross             NUMERIC(16,2) NOT NULL DEFAULT 0,
    bpjs_employee     NUMERIC(16,2) NOT NULL DEFAULT 0,
    bpjs_employer     NUMERIC(16,2) NOT NULL DEFAULT 0,
    tax               NUMERIC(16,2) NOT NULL DEFAULT 0,
    total_deductions  NUMERIC(16,2) NOT NULL DEFAULT 0,
    net               NUMERIC(16,2) NOT NULL DEFAULT 0,
    bank_name         VARCHAR(100),
    bank_account      VARCHAR(50),
    bank_account_name VARCHAR(200),
    snapshot          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (payroll_run_id, worker_id)
);

CREATE TABLE hr.payroll_item_components (
    id                BIGSERIAL PRIMARY KEY,
    company_id        INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    payroll_item_id   BIGINT NOT NULL REFERENCES hr.payroll_items(id) ON DELETE CASCADE,
    component_code    VARCHAR(50) NOT NULL,
    component_name    VARCHAR(150) NOT NULL,
    component_type    VARCHAR(30) NOT NULL
                      CHECK (component_type IN ('earning','deduction','tax','bpjs_employee','bpjs_employer')),
    amount            NUMERIC(16,2) NOT NULL DEFAULT 0,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE hr.payslips (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    payroll_item_id BIGINT NOT NULL UNIQUE REFERENCES hr.payroll_items(id) ON DELETE CASCADE,
    payslip_number  VARCHAR(80) NOT NULL,
    published_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    viewed_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE hr.payroll_disbursements (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    payroll_run_id  BIGINT NOT NULL REFERENCES hr.payroll_runs(id) ON DELETE CASCADE,
    filename        VARCHAR(200) NOT NULL,
    format          VARCHAR(20) NOT NULL DEFAULT 'csv',
    is_simulated    BOOLEAN NOT NULL DEFAULT TRUE,
    content         TEXT NOT NULL,
    total_amount    NUMERIC(16,2) NOT NULL DEFAULT 0,
    created_by      INT REFERENCES erp.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------
-- SHARED: OUTBOX, NOTIFICATIONS, HR AUDIT
-- ------------------------------------------------------------
CREATE TABLE hr.outbox_events (
    id              BIGSERIAL PRIMARY KEY,
    company_id      INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    event_id        UUID NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    event_type      VARCHAR(100) NOT NULL,
    aggregate_type  VARCHAR(50) NOT NULL,
    aggregate_id    BIGINT,
    schema_version  INT NOT NULL DEFAULT 1,
    payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
    status          VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','published','failed')),
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_outbox_status ON hr.outbox_events(company_id, status, created_at);

CREATE TABLE hr.notifications (
    id                 BIGSERIAL PRIMARY KEY,
    company_id         INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    user_id            INT REFERENCES erp.users(id) ON DELETE CASCADE,
    title              VARCHAR(200) NOT NULL,
    message            TEXT NOT NULL,
    notification_type  VARCHAR(30) NOT NULL DEFAULT 'info',
    link               TEXT,
    is_read            BOOLEAN NOT NULL DEFAULT FALSE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_user ON hr.notifications(company_id, user_id, is_read, created_at DESC);

CREATE TABLE hr.audit_changes (
    id           BIGSERIAL PRIMARY KEY,
    company_id   INT NOT NULL DEFAULT COALESCE(NULLIF(current_setting('app.current_company_id', true), '')::int, 1) REFERENCES erp.companies(id),
    user_id      INT REFERENCES erp.users(id) ON DELETE SET NULL,
    table_name   VARCHAR(100) NOT NULL,
    record_id    BIGINT,
    action       VARCHAR(20) NOT NULL,
    before_data  JSONB,
    after_data   JSONB,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ------------------------------------------------------------
-- RLS untuk seluruh tabel hr
-- ------------------------------------------------------------
DO $$
DECLARE
    t TEXT;
BEGIN
    FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'hr' LOOP
        EXECUTE format('ALTER TABLE hr.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE hr.%I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY company_isolation ON hr.%I '
            'USING (company_id = COALESCE(NULLIF(current_setting(''app.current_company_id'', true), '''')::int, 1)) '
            'WITH CHECK (company_id = COALESCE(NULLIF(current_setting(''app.current_company_id'', true), '''')::int, 1))',
            t
        );
    END LOOP;
END $$;

-- ------------------------------------------------------------
-- SEED DEFAULT COMPANY
-- ------------------------------------------------------------
INSERT INTO hr.departments (company_id, code, name)
SELECT c.id, 'GEN', 'General' FROM erp.companies c WHERE c.code = 'DEFAULT'
ON CONFLICT DO NOTHING;

INSERT INTO hr.jobs (company_id, title, job_level, grade)
SELECT c.id, 'Staff', 1, 'L1' FROM erp.companies c WHERE c.code = 'DEFAULT'
ON CONFLICT DO NOTHING;

INSERT INTO hr.locations (company_id, name, address)
SELECT c.id, 'Head Office', 'Jakarta' FROM erp.companies c WHERE c.code = 'DEFAULT'
ON CONFLICT DO NOTHING;

INSERT INTO hr.shifts (company_id, name, start_time, end_time, cross_midnight, break_minutes)
SELECT c.id, 'Regular', '08:00', '17:00', FALSE, 60 FROM erp.companies c WHERE c.code = 'DEFAULT'
ON CONFLICT DO NOTHING;

INSERT INTO hr.leave_types (company_id, code, name, is_paid) VALUES
    ((SELECT id FROM erp.companies WHERE code = 'DEFAULT'), 'ANNUAL', 'Cuti Tahunan', TRUE),
    ((SELECT id FROM erp.companies WHERE code = 'DEFAULT'), 'SICK', 'Cuti Sakit', TRUE),
    ((SELECT id FROM erp.companies WHERE code = 'DEFAULT'), 'UNPAID', 'Cuti Tanpa Gaji', FALSE)
ON CONFLICT (company_id, code) DO NOTHING;

INSERT INTO hr.leave_plans (company_id, leave_type_id, effective_from, accrual_amount, accrual_period)
SELECT lt.company_id, lt.id, DATE '2025-01-01',
       CASE lt.code WHEN 'ANNUAL' THEN 12 WHEN 'SICK' THEN 12 ELSE 0 END,
       'yearly'
FROM hr.leave_types lt
WHERE lt.company_id = (SELECT id FROM erp.companies WHERE code = 'DEFAULT');

INSERT INTO hr.pay_components (company_id, code, name, component_type, calculation_type, amount, taxable)
SELECT c.id, 'BASIC', 'Gaji Pokok', 'earning', 'fixed', 0, TRUE
FROM erp.companies c WHERE c.code = 'DEFAULT'
ON CONFLICT (company_id, code) DO NOTHING;

INSERT INTO hr.payroll_settings (
    company_id, effective_from, ptkp_amounts,
    bpjs_kesehatan_employee_rate, bpjs_kesehatan_employer_rate, bpjs_kesehatan_salary_cap,
    bpjs_jht_employee_rate, bpjs_jht_employer_rate,
    bpjs_jp_employee_rate, bpjs_jp_employer_rate, bpjs_jp_salary_cap,
    biaya_jabatan_rate, biaya_jabatan_max_annual
)
SELECT c.id, DATE '2025-01-01',
       '{"TK/0":54000000,"TK/1":58500000,"TK/2":63000000,"TK/3":67500000,"K/0":58500000,"K/1":63000000,"K/2":67500000,"K/3":72000000}'::jsonb,
       0.01, 0.04, 12000000,
       0.02, 0.037,
       0.01, 0.02, 10547400,
       0.05, 6000000
FROM erp.companies c WHERE c.code = 'DEFAULT'
ON CONFLICT DO NOTHING;

INSERT INTO hr.income_tax_brackets (company_id, effective_from, bracket_order, lower_bound, upper_bound, rate)
SELECT c.id, DATE '2025-01-01', v.ord, v.low, v.high, v.rate
FROM erp.companies c
CROSS JOIN (VALUES
    (1, 0, 60000000, 0.05),
    (2, 60000000, 250000000, 0.15),
    (3, 250000000, 500000000, 0.25),
    (4, 500000000, 5000000000, 0.30),
    (5, 5000000000, NULL::numeric, 0.35)
) AS v(ord, low, high, rate)
WHERE c.code = 'DEFAULT'
ON CONFLICT (company_id, effective_from, bracket_order) DO NOTHING;

-- Worker demo/self-service untuk seluruh user existing (semua role ERP).
INSERT INTO hr.workers (company_id, user_id, worker_no, full_name, join_date, status, tax_status)
SELECT c.id, u.id, 'EMP-' || LPAD(u.id::text, 4, '0'), u.full_name, CURRENT_DATE, 'active', 'TK/0'
FROM erp.users u
CROSS JOIN erp.companies c
WHERE c.code = 'DEFAULT'
ON CONFLICT (company_id, worker_no) DO NOTHING;

INSERT INTO hr.assignments (company_id, worker_id, department_id, job_id, location_id, start_date)
SELECT w.company_id, w.id,
       (SELECT id FROM hr.departments WHERE company_id = w.company_id AND code = 'GEN' LIMIT 1),
       (SELECT id FROM hr.jobs WHERE company_id = w.company_id ORDER BY id LIMIT 1),
       (SELECT id FROM hr.locations WHERE company_id = w.company_id ORDER BY id LIMIT 1),
       w.join_date
FROM hr.workers w
WHERE NOT EXISTS (SELECT 1 FROM hr.assignments a WHERE a.worker_id = w.id);

INSERT INTO hr.employee_compensations (company_id, worker_id, component_id, amount, effective_from)
SELECT w.company_id, w.id, pc.id, 5000000, w.join_date
FROM hr.workers w
JOIN hr.pay_components pc ON pc.company_id = w.company_id AND pc.code = 'BASIC'
WHERE NOT EXISTS (
    SELECT 1 FROM hr.employee_compensations ec WHERE ec.worker_id = w.id AND ec.component_id = pc.id
);

-- Akrual awal tahun berjalan untuk ledger append-only.
INSERT INTO hr.leave_balance_ledger (company_id, worker_id, leave_type_id, period_date, entry_type, days, note)
SELECT w.company_id, w.id, lp.leave_type_id, date_trunc('year', CURRENT_DATE)::date, 'accrual', lp.accrual_amount, 'Initial yearly accrual'
FROM hr.workers w
JOIN hr.leave_plans lp ON lp.company_id = w.company_id AND lp.accrual_amount > 0
WHERE NOT EXISTS (
    SELECT 1 FROM hr.leave_balance_ledger lb
    WHERE lb.worker_id = w.id AND lb.leave_type_id = lp.leave_type_id
      AND lb.period_date = date_trunc('year', CURRENT_DATE)::date
);

-- ------------------------------------------------------------
-- APPEND-ONLY GUARDS
-- ------------------------------------------------------------
CREATE OR REPLACE FUNCTION hr.prevent_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'Table % is append-only; use an adjustment record instead of %', TG_TABLE_NAME, TG_OP;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_leave_ledger_no_update_delete
BEFORE UPDATE OR DELETE ON hr.leave_balance_ledger
FOR EACH ROW EXECUTE FUNCTION hr.prevent_mutation();

CREATE TRIGGER trg_raw_time_events_no_update_delete
BEFORE UPDATE OR DELETE ON hr.raw_time_events
FOR EACH ROW EXECUTE FUNCTION hr.prevent_mutation();
