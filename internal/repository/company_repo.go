package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
)

type CompanyRepo struct {
	db *pgxpool.Pool
}

func NewCompanyRepo(db *pgxpool.Pool) *CompanyRepo {
	return &CompanyRepo{db: db}
}

func (r *CompanyRepo) ListByUser(ctx context.Context, userID int) ([]model.CompanyAccess, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.id, c.code, c.name, uc.role_id, r.name, uc.is_default
		FROM erp.user_companies uc
		JOIN erp.companies c ON c.id = uc.company_id
		JOIN erp.roles r ON r.id = uc.role_id
		WHERE uc.user_id = $1 AND uc.is_active = TRUE AND c.is_active = TRUE
		ORDER BY uc.is_default DESC, c.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.CompanyAccess, 0)
	for rows.Next() {
		var a model.CompanyAccess
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.RoleID, &a.RoleName, &a.IsDefault); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *CompanyRepo) FindMembership(ctx context.Context, userID, companyID int) (*model.CompanyAccess, error) {
	var a model.CompanyAccess
	err := r.db.QueryRow(ctx, `
		SELECT c.id, c.code, c.name, uc.role_id, r.name, uc.is_default
		FROM erp.user_companies uc
		JOIN erp.companies c ON c.id = uc.company_id
		JOIN erp.roles r ON r.id = uc.role_id
		WHERE uc.user_id = $1 AND uc.company_id = $2
		  AND uc.is_active = TRUE AND c.is_active = TRUE`, userID, companyID).Scan(
		&a.ID, &a.Code, &a.Name, &a.RoleID, &a.RoleName, &a.IsDefault)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *CompanyRepo) FindDefaultMembership(ctx context.Context, userID int) (*model.CompanyAccess, error) {
	var a model.CompanyAccess
	err := r.db.QueryRow(ctx, `
		SELECT c.id, c.code, c.name, uc.role_id, r.name, uc.is_default
		FROM erp.user_companies uc
		JOIN erp.companies c ON c.id = uc.company_id
		JOIN erp.roles r ON r.id = uc.role_id
		WHERE uc.user_id = $1 AND uc.is_active = TRUE AND c.is_active = TRUE
		ORDER BY uc.is_default DESC, c.id
		LIMIT 1`, userID).Scan(
		&a.ID, &a.Code, &a.Name, &a.RoleID, &a.RoleName, &a.IsDefault)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *CompanyRepo) ListAll(ctx context.Context) ([]model.Company, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, COALESCE(legal_name,''), COALESCE(npwp,''), COALESCE(address,''),
		       COALESCE(phone,''), COALESCE(email,''), timezone, currency, is_active, created_at, updated_at
		FROM erp.companies ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Company, 0)
	for rows.Next() {
		var c model.Company
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.LegalName, &c.NPWP, &c.Address,
			&c.Phone, &c.Email, &c.Timezone, &c.Currency, &c.IsActive, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CompanyRepo) FindByID(ctx context.Context, id int) (*model.Company, error) {
	var c model.Company
	err := r.db.QueryRow(ctx, `
		SELECT id, code, name, COALESCE(legal_name,''), COALESCE(npwp,''), COALESCE(address,''),
		       COALESCE(phone,''), COALESCE(email,''), timezone, currency, is_active, created_at, updated_at
		FROM erp.companies WHERE id = $1`, id).Scan(
		&c.ID, &c.Code, &c.Name, &c.LegalName, &c.NPWP, &c.Address,
		&c.Phone, &c.Email, &c.Timezone, &c.Currency, &c.IsActive, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *CompanyRepo) Create(ctx context.Context, req model.CreateCompanyRequest, creatorUserID int) (*model.Company, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	timezone := req.Timezone
	if timezone == "" {
		timezone = "Asia/Jakarta"
	}
	currency := req.Currency
	if currency == "" {
		currency = "IDR"
	}

	var id int
	err = tx.QueryRow(ctx, `
		INSERT INTO erp.companies (code, name, legal_name, npwp, address, phone, email, timezone, currency)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		req.Code, req.Name, req.LegalName, req.NPWP, req.Address, req.Phone, req.Email, timezone, currency).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create company: %w", err)
	}

	var adminRoleID int
	if err := tx.QueryRow(ctx, `SELECT id FROM erp.roles WHERE name = 'admin' LIMIT 1`).Scan(&adminRoleID); err != nil {
		return nil, fmt.Errorf("admin role not found: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO erp.user_companies (user_id, company_id, role_id, is_default)
		VALUES ($1,$2,$3,FALSE)
		ON CONFLICT (user_id, company_id) DO UPDATE SET role_id = EXCLUDED.role_id, is_active = TRUE`,
		creatorUserID, id, adminRoleID); err != nil {
		return nil, err
	}

	// Set konteks RLS ke company baru (transaction-local) agar seeding HR
	// default tidak terkena policy company lama.
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_company_id', $1, true)`, strconv.Itoa(id)); err != nil {
		return nil, err
	}
	if err := provisionCompanyHRDefaults(ctx, tx, id); err != nil {
		return nil, fmt.Errorf("failed to provision HR defaults: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, id)
}

// provisionCompanyHRDefaults menyiapkan konfigurasi HR minimum untuk company baru
// (department, job, lokasi, shift, cuti, komponen gaji, parameter pajak/BPJS).
func provisionCompanyHRDefaults(ctx context.Context, tx pgx.Tx, companyID int) error {
	if _, err := tx.Exec(ctx, `INSERT INTO hr.departments (company_id, code, name) VALUES ($1,'GEN','General')`, companyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.jobs (company_id, title, job_level, grade) VALUES ($1,'Staff',1,'L1')`, companyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.locations (company_id, name, address) VALUES ($1,'Head Office','Jakarta')`, companyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.shifts (company_id, name, start_time, end_time, cross_midnight, break_minutes) VALUES ($1,'Regular','08:00','17:00',FALSE,60)`, companyID); err != nil {
		return err
	}
	var annualID, sickID int
	if err := tx.QueryRow(ctx, `INSERT INTO hr.leave_types (company_id, code, name, is_paid) VALUES ($1,'ANNUAL','Cuti Tahunan',TRUE) RETURNING id`, companyID).Scan(&annualID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO hr.leave_types (company_id, code, name, is_paid) VALUES ($1,'SICK','Cuti Sakit',TRUE) RETURNING id`, companyID).Scan(&sickID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO hr.leave_types (company_id, code, name, is_paid) VALUES ($1,'UNPAID','Cuti Tanpa Gaji',FALSE)`, companyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO hr.leave_plans (company_id, leave_type_id, effective_from, accrual_amount, accrual_period)
		VALUES ($1,$2,CURRENT_DATE,12,'yearly'), ($1,$3,CURRENT_DATE,12,'yearly')`, companyID, annualID, sickID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO hr.pay_components (company_id, code, name, component_type, calculation_type, amount, taxable)
		VALUES ($1,'BASIC','Gaji Pokok','earning','fixed',0,TRUE)`, companyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO hr.payroll_settings (
			company_id, effective_from, ptkp_amounts,
			bpjs_kesehatan_employee_rate, bpjs_kesehatan_employer_rate, bpjs_kesehatan_salary_cap,
			bpjs_jht_employee_rate, bpjs_jht_employer_rate, bpjs_jp_employee_rate, bpjs_jp_employer_rate,
			bpjs_jp_salary_cap, biaya_jabatan_rate, biaya_jabatan_max_annual)
		VALUES ($1, CURRENT_DATE,
			'{"TK/0":54000000,"TK/1":58500000,"TK/2":63000000,"TK/3":67500000,"K/0":58500000,"K/1":63000000,"K/2":67500000,"K/3":72000000}'::jsonb,
			0.01,0.04,12000000,0.02,0.037,0.01,0.02,10547400,0.05,6000000)`, companyID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO hr.income_tax_brackets (company_id, effective_from, bracket_order, lower_bound, upper_bound, rate)
		VALUES
			($1, CURRENT_DATE, 1, 0, 60000000, 0.05),
			($1, CURRENT_DATE, 2, 60000000, 250000000, 0.15),
			($1, CURRENT_DATE, 3, 250000000, 500000000, 0.25),
			($1, CURRENT_DATE, 4, 500000000, 5000000000, 0.30),
			($1, CURRENT_DATE, 5, 5000000000, NULL, 0.35)`, companyID); err != nil {
		return err
	}
	return nil
}

func (r *CompanyRepo) Update(ctx context.Context, id int, req model.UpdateCompanyRequest) (*model.Company, error) {
	query := `UPDATE erp.companies SET updated_at = NOW()`
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		query += fmt.Sprintf(", %s = $%d", col, idx)
		args = append(args, val)
		idx++
	}
	if req.Name != "" {
		add("name", req.Name)
	}
	if req.LegalName != "" {
		add("legal_name", req.LegalName)
	}
	if req.NPWP != "" {
		add("npwp", req.NPWP)
	}
	if req.Address != "" {
		add("address", req.Address)
	}
	if req.Phone != "" {
		add("phone", req.Phone)
	}
	if req.Email != "" {
		add("email", req.Email)
	}
	if req.Timezone != "" {
		add("timezone", req.Timezone)
	}
	if req.Currency != "" {
		add("currency", req.Currency)
	}
	if req.IsActive != nil {
		add("is_active", *req.IsActive)
	}
	query += fmt.Sprintf(" WHERE id = $%d", idx)
	args = append(args, id)
	tag, err := r.db.Exec(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	return r.FindByID(ctx, id)
}

func (r *CompanyRepo) AddMember(ctx context.Context, companyID int, req model.AddCompanyMemberRequest) error {
	if req.RoleID == 0 {
		return errors.New("role_id is required")
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO erp.user_companies (user_id, company_id, role_id, is_default, is_active)
		VALUES ($1,$2,$3,$4,TRUE)
		ON CONFLICT (user_id, company_id)
		DO UPDATE SET role_id = EXCLUDED.role_id, is_default = EXCLUDED.is_default, is_active = TRUE, updated_at = NOW()`,
		req.UserID, companyID, req.RoleID, req.IsDefault); err != nil {
		return fmt.Errorf("failed to add company member: %w", err)
	}
	return nil
}
