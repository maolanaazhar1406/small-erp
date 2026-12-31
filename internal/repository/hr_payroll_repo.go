package repository

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/user/small-erp/internal/hris"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/tenant"
)

var payrollPeriodRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// ---------- PAY COMPONENTS ----------

func (r *HRRepo) ListPayComponents(ctx context.Context) ([]model.PayComponent, error) {
	companyID := tenant.CompanyID(ctx)
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, component_type, calculation_type, amount::float8, percentage::float8,
		       taxable, is_active, created_at, updated_at
		FROM hr.pay_components WHERE company_id=$1 ORDER BY id`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.PayComponent, 0)
	for rows.Next() {
		var c model.PayComponent
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.ComponentType, &c.CalculationType, &c.Amount, &c.Percentage,
			&c.Taxable, &c.IsActive, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *HRRepo) GetPayComponent(ctx context.Context, id int) (*model.PayComponent, error) {
	companyID := tenant.CompanyID(ctx)
	var c model.PayComponent
	err := r.db.QueryRow(ctx, `
		SELECT id, code, name, component_type, calculation_type, amount::float8, percentage::float8,
		       taxable, is_active, created_at, updated_at
		FROM hr.pay_components WHERE id=$1 AND company_id=$2`, id, companyID).Scan(
		&c.ID, &c.Code, &c.Name, &c.ComponentType, &c.CalculationType, &c.Amount, &c.Percentage,
		&c.Taxable, &c.IsActive, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *HRRepo) CreatePayComponent(ctx context.Context, req model.PayComponentRequest, actorUserID int) (*model.PayComponent, error) {
	companyID := tenant.CompanyID(ctx)
	if req.Code == "" || req.Name == "" {
		return nil, errors.New("code and name are required")
	}
	if req.ComponentType != "earning" && req.ComponentType != "deduction" {
		return nil, errors.New("component_type must be earning or deduction")
	}
	calcType := req.CalculationType
	if calcType == "" {
		calcType = "fixed"
	}
	if calcType != "fixed" && calcType != "percent_of_basic" {
		return nil, errors.New("calculation_type must be fixed or percent_of_basic")
	}
	taxable := true
	if req.Taxable != nil {
		taxable = *req.Taxable
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id int
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.pay_components (company_id, code, name, component_type, calculation_type, amount, percentage, taxable, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
		companyID, req.Code, req.Name, req.ComponentType, calcType, req.Amount, req.Percentage, taxable, isActive).Scan(&id); err != nil {
		return nil, fmt.Errorf("failed to create pay component: %w", err)
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.pay_components", int64(id), "create", nil, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetPayComponent(ctx, id)
}

func (r *HRRepo) UpdatePayComponent(ctx context.Context, id int, req model.PayComponentRequest, actorUserID int) (*model.PayComponent, error) {
	companyID := tenant.CompanyID(ctx)
	existing, err := r.GetPayComponent(ctx, id)
	if err != nil {
		return nil, err
	}
	calcType := req.CalculationType
	if calcType == "" {
		calcType = existing.CalculationType
	}
	if req.ComponentType == "" {
		req.ComponentType = existing.ComponentType
	}
	if req.ComponentType != "earning" && req.ComponentType != "deduction" {
		return nil, errors.New("component_type must be earning or deduction")
	}
	taxable := existing.Taxable
	if req.Taxable != nil {
		taxable = *req.Taxable
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if req.Code == "" {
		req.Code = existing.Code
	}
	if req.Name == "" {
		req.Name = existing.Name
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE hr.pay_components SET code=$1, name=$2, component_type=$3, calculation_type=$4,
		       amount=$5, percentage=$6, taxable=$7, is_active=$8, updated_at=NOW()
		WHERE id=$9 AND company_id=$10`,
		req.Code, req.Name, req.ComponentType, calcType, req.Amount, req.Percentage, taxable, isActive, id, companyID); err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.pay_components", int64(id), "update", existing, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetPayComponent(ctx, id)
}

func (r *HRRepo) DeletePayComponent(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.pay_components WHERE id=$1 AND company_id=$2`, id, companyID)
	if err != nil {
		return fmt.Errorf("failed to delete pay component: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ---------- EMPLOYEE COMPENSATIONS ----------

func (r *HRRepo) ListCompensations(ctx context.Context, workerID int) ([]model.Compensation, error) {
	companyID := tenant.CompanyID(ctx)
	rows, err := r.db.Query(ctx, `
		SELECT ec.id, ec.worker_id, w.worker_no, w.full_name, ec.component_id, c.code, c.name,
		       ec.amount::float8, to_char(ec.effective_from,'YYYY-MM-DD'),
		       COALESCE(to_char(ec.effective_to,'YYYY-MM-DD'),''), ec.created_at
		FROM hr.employee_compensations ec
		JOIN hr.workers w ON w.id = ec.worker_id AND w.company_id = ec.company_id
		JOIN hr.pay_components c ON c.id = ec.component_id AND c.company_id = ec.company_id
		WHERE ec.company_id=$1 AND ($2=0 OR ec.worker_id=$2)
		ORDER BY ec.worker_id, ec.effective_from DESC, ec.id DESC`, companyID, workerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Compensation, 0)
	for rows.Next() {
		var c model.Compensation
		var effTo string
		if err := rows.Scan(&c.ID, &c.WorkerID, &c.WorkerNo, &c.WorkerName, &c.ComponentID, &c.ComponentCode, &c.ComponentName,
			&c.Amount, &c.EffectiveFrom, &effTo, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.EffectiveTo = datePtr(effTo)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *HRRepo) CreateCompensation(ctx context.Context, req model.CompensationRequest, actorUserID int) (*model.Compensation, error) {
	companyID := tenant.CompanyID(ctx)
	if req.WorkerID <= 0 || req.ComponentID <= 0 {
		return nil, errors.New("worker_id and component_id are required")
	}
	if req.EffectiveFrom == "" {
		req.EffectiveFrom = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", req.EffectiveFrom); err != nil {
		return nil, errors.New("invalid effective_from format (YYYY-MM-DD)")
	}
	if req.EffectiveTo != "" {
		if _, err := time.Parse("2006-01-02", req.EffectiveTo); err != nil {
			return nil, errors.New("invalid effective_to format (YYYY-MM-DD)")
		}
	}
	// Pastikan worker & component milik company aktif.
	var exists int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.workers WHERE id=$1 AND company_id=$2`, req.WorkerID, companyID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, errors.New("worker not found")
	}
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.pay_components WHERE id=$1 AND company_id=$2`, req.ComponentID, companyID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, errors.New("pay component not found")
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id int
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.employee_compensations (company_id, worker_id, component_id, amount, effective_from, effective_to)
		VALUES ($1,$2,$3,$4,$5::date,NULLIF($6,'')::date) RETURNING id`,
		companyID, req.WorkerID, req.ComponentID, req.Amount, req.EffectiveFrom, req.EffectiveTo).Scan(&id); err != nil {
		return nil, fmt.Errorf("failed to create compensation: %w", err)
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.employee_compensations", int64(id), "create", nil, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	list, err := r.ListCompensations(ctx, req.WorkerID)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, pgx.ErrNoRows
}

func (r *HRRepo) DeleteCompensation(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.employee_compensations WHERE id=$1 AND company_id=$2`, id, companyID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ---------- PAYROLL SETTINGS & BRACKETS ----------

const payrollSettingsSelect = `
	SELECT id, to_char(effective_from,'YYYY-MM-DD'), COALESCE(to_char(effective_to,'YYYY-MM-DD'),''),
	       ptkp_amounts::text,
	       bpjs_kesehatan_employee_rate::float8, bpjs_kesehatan_employer_rate::float8, bpjs_kesehatan_salary_cap::float8,
	       bpjs_jht_employee_rate::float8, bpjs_jht_employer_rate::float8,
	       bpjs_jp_employee_rate::float8, bpjs_jp_employer_rate::float8, bpjs_jp_salary_cap::float8,
	       biaya_jabatan_rate::float8, biaya_jabatan_max_annual::float8, created_at
	FROM hr.payroll_settings`

func scanPayrollSettings(row pgx.Row) (*model.PayrollSettings, error) {
	var s model.PayrollSettings
	var effectiveTo, ptkpRaw string
	if err := row.Scan(&s.ID, &s.EffectiveFrom, &effectiveTo, &ptkpRaw,
		&s.BpjsKesehatanEmployeeRate, &s.BpjsKesehatanEmployerRate, &s.BpjsKesehatanSalaryCap,
		&s.BpjsJHTEmployeeRate, &s.BpjsJHTEmployerRate,
		&s.BpjsJPEmployeeRate, &s.BpjsJPEmployerRate, &s.BpjsJPSalaryCap,
		&s.BiayaJabatanRate, &s.BiayaJabatanMaxAnnual, &s.CreatedAt); err != nil {
		return nil, err
	}
	s.EffectiveTo = datePtr(effectiveTo)
	s.PTKPAmounts = map[string]float64{}
	_ = json.Unmarshal([]byte(ptkpRaw), &s.PTKPAmounts)
	return &s, nil
}

func (r *HRRepo) GetPayrollSettings(ctx context.Context) (*model.PayrollSettings, error) {
	companyID := tenant.CompanyID(ctx)
	s, err := scanPayrollSettings(r.db.QueryRow(ctx, payrollSettingsSelect+`
		WHERE company_id=$1 ORDER BY (effective_from <= CURRENT_DATE) DESC, effective_from DESC, id DESC LIMIT 1`, companyID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Default aman sesuai ketentuan umum; tetap configurable lewat update.
			defaults := &model.PayrollSettings{
				EffectiveFrom: time.Now().Format("2006-01-02"),
				PTKPAmounts: map[string]float64{"TK/0": 54000000, "TK/1": 58500000, "TK/2": 63000000, "TK/3": 67500000,
					"K/0": 58500000, "K/1": 63000000, "K/2": 67500000, "K/3": 72000000},
				BpjsKesehatanEmployeeRate: 0.01, BpjsKesehatanEmployerRate: 0.04, BpjsKesehatanSalaryCap: 12000000,
				BpjsJHTEmployeeRate: 0.02, BpjsJHTEmployerRate: 0.037,
				BpjsJPEmployeeRate: 0.01, BpjsJPEmployerRate: 0.02, BpjsJPSalaryCap: 10547400,
				BiayaJabatanRate: 0.05, BiayaJabatanMaxAnnual: 6000000,
			}
			return defaults, nil
		}
		return nil, err
	}
	return s, nil
}

func (r *HRRepo) UpdatePayrollSettings(ctx context.Context, req model.PayrollSettings, actorUserID int) (*model.PayrollSettings, error) {
	companyID := tenant.CompanyID(ctx)
	if req.PTKPAmounts == nil {
		req.PTKPAmounts = map[string]float64{}
	}
	ptkpRaw, err := json.Marshal(req.PTKPAmounts)
	if err != nil {
		return nil, err
	}
	if req.EffectiveFrom == "" {
		req.EffectiveFrom = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", req.EffectiveFrom); err != nil {
		return nil, errors.New("invalid effective_from format (YYYY-MM-DD)")
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Versi pengaturan dikunci berdasarkan effective_from. Tanggal yang sama
	// memperbarui versi tersebut; tanggal baru membuat versi baru sehingga
	// perhitungan periode lampau tetap memakai parameter yang berlaku saat itu.
	var id int
	err = tx.QueryRow(ctx, `
		SELECT id FROM hr.payroll_settings
		WHERE company_id=$1 AND effective_from=$2::date
		ORDER BY id DESC LIMIT 1 FOR UPDATE`, companyID, req.EffectiveFrom).Scan(&id)
	auditAction := "update"
	if errors.Is(err, pgx.ErrNoRows) {
		auditAction = "create"
		if err := tx.QueryRow(ctx, `
			INSERT INTO hr.payroll_settings (company_id, effective_from, ptkp_amounts,
			    bpjs_kesehatan_employee_rate, bpjs_kesehatan_employer_rate, bpjs_kesehatan_salary_cap,
			    bpjs_jht_employee_rate, bpjs_jht_employer_rate, bpjs_jp_employee_rate, bpjs_jp_employer_rate,
			    bpjs_jp_salary_cap, biaya_jabatan_rate, biaya_jabatan_max_annual)
			VALUES ($1,$2::date,$3::jsonb,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`,
			companyID, req.EffectiveFrom, string(ptkpRaw),
			req.BpjsKesehatanEmployeeRate, req.BpjsKesehatanEmployerRate, req.BpjsKesehatanSalaryCap,
			req.BpjsJHTEmployeeRate, req.BpjsJHTEmployerRate, req.BpjsJPEmployeeRate, req.BpjsJPEmployerRate,
			req.BpjsJPSalaryCap, req.BiayaJabatanRate, req.BiayaJabatanMaxAnnual).Scan(&id); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE hr.payroll_settings SET ptkp_amounts=$1::jsonb,
			    bpjs_kesehatan_employee_rate=$2, bpjs_kesehatan_employer_rate=$3, bpjs_kesehatan_salary_cap=$4,
			    bpjs_jht_employee_rate=$5, bpjs_jht_employer_rate=$6, bpjs_jp_employee_rate=$7, bpjs_jp_employer_rate=$8,
			    bpjs_jp_salary_cap=$9, biaya_jabatan_rate=$10, biaya_jabatan_max_annual=$11
			WHERE id=$12 AND company_id=$13`,
			string(ptkpRaw),
			req.BpjsKesehatanEmployeeRate, req.BpjsKesehatanEmployerRate, req.BpjsKesehatanSalaryCap,
			req.BpjsJHTEmployeeRate, req.BpjsJHTEmployerRate, req.BpjsJPEmployeeRate, req.BpjsJPEmployerRate,
			req.BpjsJPSalaryCap, req.BiayaJabatanRate, req.BiayaJabatanMaxAnnual, id, companyID); err != nil {
			return nil, err
		}
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.payroll_settings", int64(id), auditAction, nil, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetPayrollSettings(ctx)
}

func (r *HRRepo) GetIncomeTaxBrackets(ctx context.Context) ([]model.IncomeTaxBracket, error) {
	companyID := tenant.CompanyID(ctx)
	var effectiveFrom string
	err := r.db.QueryRow(ctx, `
		SELECT to_char(effective_from,'YYYY-MM-DD') FROM hr.income_tax_brackets
		WHERE company_id=$1 ORDER BY (effective_from <= CURRENT_DATE) DESC, effective_from DESC LIMIT 1`, companyID).Scan(&effectiveFrom)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []model.IncomeTaxBracket{}, nil
		}
		return nil, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT bracket_order, lower_bound::float8, upper_bound::float8, rate::float8
		FROM hr.income_tax_brackets WHERE company_id=$1 AND effective_from=$2::date ORDER BY bracket_order`, companyID, effectiveFrom)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.IncomeTaxBracket, 0)
	for rows.Next() {
		var b model.IncomeTaxBracket
		if err := rows.Scan(&b.BracketOrder, &b.LowerBound, &b.UpperBound, &b.Rate); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *HRRepo) ReplaceIncomeTaxBrackets(ctx context.Context, effectiveFrom string, brackets []model.IncomeTaxBracket, actorUserID int) ([]model.IncomeTaxBracket, error) {
	companyID := tenant.CompanyID(ctx)
	if effectiveFrom == "" {
		effectiveFrom = fmt.Sprintf("%d-01-01", time.Now().Year())
	}
	if _, err := time.Parse("2006-01-02", effectiveFrom); err != nil {
		return nil, errors.New("invalid effective_from format (YYYY-MM-DD)")
	}
	if len(brackets) == 0 {
		return nil, errors.New("brackets are required")
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM hr.income_tax_brackets WHERE company_id=$1 AND effective_from=$2::date`, companyID, effectiveFrom); err != nil {
		return nil, err
	}
	for i, b := range brackets {
		order := b.BracketOrder
		if order <= 0 {
			order = i + 1
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO hr.income_tax_brackets (company_id, effective_from, bracket_order, lower_bound, upper_bound, rate)
			VALUES ($1,$2::date,$3,$4,$5,$6)`, companyID, effectiveFrom, order, b.LowerBound, b.UpperBound, b.Rate); err != nil {
			return nil, err
		}
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.income_tax_brackets", 0, "replace", nil, brackets); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetIncomeTaxBrackets(ctx)
}

// ---------- PAYROLL RUNS ----------

const payrollRunSelect = `
	SELECT r.id, r.period, r.status, r.total_gross::float8, r.total_deductions::float8, r.total_tax::float8,
	       r.total_bpjs_employee::float8, r.total_bpjs_employer::float8, r.total_net::float8,
	       r.calculated_at, r.approved_by, r.approved_at, r.paid_at, COALESCE(r.disbursement_reference,''),
	       r.created_by, r.created_at, r.updated_at,
	       (SELECT COUNT(*) FROM hr.payroll_items i WHERE i.payroll_run_id=r.id AND i.company_id=r.company_id)::int
	FROM hr.payroll_runs r`

func scanPayrollRun(row pgx.Row) (*model.PayrollRun, error) {
	var run model.PayrollRun
	if err := row.Scan(&run.ID, &run.Period, &run.Status, &run.TotalGross, &run.TotalDeductions, &run.TotalTax,
		&run.TotalBpjsEmployee, &run.TotalBpjsEmployer, &run.TotalNet,
		&run.CalculatedAt, &run.ApprovedBy, &run.ApprovedAt, &run.PaidAt, &run.DisbursementReference,
		&run.CreatedBy, &run.CreatedAt, &run.UpdatedAt, &run.ItemCount); err != nil {
		return nil, err
	}
	return &run, nil
}

func (r *HRRepo) ListPayrollRuns(ctx context.Context, page, perPage int, period string) ([]model.PayrollRun, int, error) {
	companyID := tenant.CompanyID(ctx)
	if page < 1 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.payroll_runs WHERE company_id=$1 AND ($2='' OR period=$2)`, companyID, period).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, payrollRunSelect+`
		WHERE r.company_id=$1 AND ($2='' OR r.period=$2)
		ORDER BY r.period DESC, r.id DESC LIMIT $3 OFFSET $4`, companyID, period, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.PayrollRun, 0)
	for rows.Next() {
		run, err := scanPayrollRun(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *run)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) GetPayrollRun(ctx context.Context, id int) (*model.PayrollRun, error) {
	companyID := tenant.CompanyID(ctx)
	return scanPayrollRun(r.db.QueryRow(ctx, payrollRunSelect+` WHERE r.id=$1 AND r.company_id=$2`, id, companyID))
}

func (r *HRRepo) CreatePayrollRun(ctx context.Context, period string, actorUserID int) (*model.PayrollRun, error) {
	companyID := tenant.CompanyID(ctx)
	if !payrollPeriodRe.MatchString(period) {
		return nil, errors.New("period must use YYYY-MM format")
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id int
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.payroll_runs (company_id, period, status, created_by)
		VALUES ($1,$2,'draft',$3) RETURNING id`, companyID, period, actorUserID).Scan(&id); err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, errors.New("payroll run already exists for this period")
		}
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.payroll_runs", int64(id), "create", nil, map[string]any{"period": period}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetPayrollRun(ctx, id)
}

func (r *HRRepo) loadSettingsTx(ctx context.Context, tx pgx.Tx, companyID int, periodEnd string) (*model.PayrollSettings, error) {
	s, err := scanPayrollSettings(tx.QueryRow(ctx, payrollSettingsSelect+`
		WHERE company_id=$1 AND effective_from <= $2::date
		ORDER BY effective_from DESC, id DESC LIMIT 1`, companyID, periodEnd))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("payroll settings not configured")
		}
		return nil, err
	}
	return s, nil
}

func (r *HRRepo) loadBracketsTx(ctx context.Context, tx pgx.Tx, companyID int, periodEnd string) ([]model.IncomeTaxBracket, error) {
	var effectiveFrom string
	err := tx.QueryRow(ctx, `
		SELECT to_char(effective_from,'YYYY-MM-DD') FROM hr.income_tax_brackets
		WHERE company_id=$1 AND effective_from <= $2::date
		ORDER BY effective_from DESC LIMIT 1`, companyID, periodEnd).Scan(&effectiveFrom)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("income tax brackets not configured")
		}
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT bracket_order, lower_bound::float8, upper_bound::float8, rate::float8
		FROM hr.income_tax_brackets WHERE company_id=$1 AND effective_from=$2::date ORDER BY bracket_order`, companyID, effectiveFrom)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.IncomeTaxBracket, 0)
	for rows.Next() {
		var b model.IncomeTaxBracket
		if err := rows.Scan(&b.BracketOrder, &b.LowerBound, &b.UpperBound, &b.Rate); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

type workerCompRow struct {
	workerID, userID             int
	hasUser                      bool
	taxStatus, bankName          string
	bankAccount, bankAccountName string
}

type compRow struct {
	code, name, compType, calcType string
	amount, percentage             float64
	taxable                        bool
}

func (r *HRRepo) CalculatePayrollRun(ctx context.Context, runID, actorUserID int) (*model.PayrollRun, error) {
	companyID := tenant.CompanyID(ctx)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var period, status string
	if err := tx.QueryRow(ctx, `SELECT period, status FROM hr.payroll_runs WHERE id=$1 AND company_id=$2 FOR UPDATE`, runID, companyID).Scan(&period, &status); err != nil {
		return nil, err
	}
	if status != "draft" && status != "calculated" {
		return nil, errors.New("payroll run can only be calculated from draft or calculated status")
	}
	periodStart, err := time.Parse("2006-01", period)
	if err != nil {
		return nil, errors.New("invalid payroll period")
	}
	periodEnd := periodStart.AddDate(0, 1, -1)
	startStr := periodStart.Format("2006-01-02")
	endStr := periodEnd.Format("2006-01-02")

	settings, err := r.loadSettingsTx(ctx, tx, companyID, endStr)
	if err != nil {
		return nil, err
	}
	bracketsModel, err := r.loadBracketsTx(ctx, tx, companyID, endStr)
	if err != nil {
		return nil, err
	}
	brackets := make([]hris.TaxBracket, 0, len(bracketsModel))
	for _, b := range bracketsModel {
		brackets = append(brackets, hris.TaxBracket{LowerBound: b.LowerBound, UpperBound: b.UpperBound, Rate: b.Rate})
	}

	// Recalculate: hapus item lama (hanya draft/calculated).
	if _, err := tx.Exec(ctx, `DELETE FROM hr.payroll_items WHERE payroll_run_id=$1 AND company_id=$2`, runID, companyID); err != nil {
		return nil, err
	}

	workerRows, err := tx.Query(ctx, `
		SELECT id, user_id, tax_status, COALESCE(bank_name,''), COALESCE(bank_account,''), COALESCE(bank_account_name,'')
		FROM hr.workers WHERE company_id=$1 AND status='active' ORDER BY id`, companyID)
	if err != nil {
		return nil, err
	}
	var workers []workerCompRow
	for workerRows.Next() {
		var w workerCompRow
		var uid *int
		if err := workerRows.Scan(&w.workerID, &uid, &w.taxStatus, &w.bankName, &w.bankAccount, &w.bankAccountName); err != nil {
			workerRows.Close()
			return nil, err
		}
		if uid != nil {
			w.userID = *uid
			w.hasUser = true
		}
		workers = append(workers, w)
	}
	workerRows.Close()
	if err := workerRows.Err(); err != nil {
		return nil, err
	}

	var totalGross, totalDeductions, totalTax, totalBpjsEmp, totalBpjsEr, totalNet float64

	for _, w := range workers {
		crows, err := tx.Query(ctx, `
			SELECT DISTINCT ON (ec.component_id) c.code, c.name, c.component_type, c.calculation_type,
			       ec.amount::float8, c.percentage::float8, c.taxable
			FROM hr.employee_compensations ec
			JOIN hr.pay_components c ON c.id=ec.component_id AND c.company_id=ec.company_id AND c.is_active=TRUE
			WHERE ec.company_id=$1 AND ec.worker_id=$2
			  AND ec.effective_from <= $3::date AND (ec.effective_to IS NULL OR ec.effective_to >= $4::date)
			ORDER BY ec.component_id, ec.effective_from DESC, ec.id DESC`, companyID, w.workerID, endStr, startStr)
		if err != nil {
			return nil, err
		}
		var comps []compRow
		for crows.Next() {
			var c compRow
			if err := crows.Scan(&c.code, &c.name, &c.compType, &c.calcType, &c.amount, &c.percentage, &c.taxable); err != nil {
				crows.Close()
				return nil, err
			}
			comps = append(comps, c)
		}
		crows.Close()
		if err := crows.Err(); err != nil {
			return nil, err
		}

		fixedBase := 0.0
		for _, c := range comps {
			if c.compType == "earning" && c.calcType == "fixed" {
				fixedBase += c.amount
			}
		}
		var earnings []hris.PayrollEarning
		var deductionComps []struct {
			code, name string
			amount     float64
		}
		otherDeductions := 0.0
		for _, c := range comps {
			amt := c.amount
			if c.calcType == "percent_of_basic" {
				amt = fixedBase * c.percentage / 100
			}
			if c.compType == "earning" {
				earnings = append(earnings, hris.PayrollEarning{Code: c.code, Name: c.name, Amount: amt, Taxable: c.taxable})
			} else if c.compType == "deduction" && amt > 0 {
				deductionComps = append(deductionComps, struct {
					code, name string
					amount     float64
				}{c.code, c.name, amt})
				otherDeductions += amt
			}
		}

		settingsCfg := hris.PayrollSettingsConfig{
			PTKPAmounts:           settings.PTKPAmounts,
			KesehatanEmployeeRate: settings.BpjsKesehatanEmployeeRate,
			KesehatanEmployerRate: settings.BpjsKesehatanEmployerRate,
			KesehatanSalaryCap:    settings.BpjsKesehatanSalaryCap,
			JHTEmployeeRate:       settings.BpjsJHTEmployeeRate,
			JHTEmployerRate:       settings.BpjsJHTEmployerRate,
			JPEmployeeRate:        settings.BpjsJPEmployeeRate,
			JPEmployerRate:        settings.BpjsJPEmployerRate,
			JPSalaryCap:           settings.BpjsJPSalaryCap,
			BiayaJabatanRate:      settings.BiayaJabatanRate,
			BiayaJabatanMaxAnnual: settings.BiayaJabatanMaxAnnual,
		}
		res := hris.CalculatePayroll(hris.PayrollCalcInput{
			TaxStatus: w.taxStatus, Earnings: earnings, Settings: settingsCfg, Brackets: brackets,
		})
		deductions := round2(res.TotalDeductions + otherDeductions)
		net := round2(res.Gross - deductions)

		snapshotBytes, _ := json.Marshal(map[string]any{
			"tax_status": w.taxStatus, "gross": res.Gross, "taxable_gross": res.TaxableGross,
			"biaya_jabatan": res.BiayaJabatan, "ptkp": res.PTKP, "pkp": res.PKP,
			"tax_annual": res.TaxAnnual, "tax": res.Tax,
			"bpjs_employee": res.BpjsEmployeeTotal, "bpjs_employer": res.BpjsEmployerTotal,
			"other_deductions": round2(otherDeductions), "net": net,
		})

		var itemID int
		if err := tx.QueryRow(ctx, `
			INSERT INTO hr.payroll_items (company_id, payroll_run_id, worker_id, gross, bpjs_employee, bpjs_employer,
			    tax, total_deductions, net, bank_name, bank_account, bank_account_name, snapshot)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb) RETURNING id`,
			companyID, runID, w.workerID, res.Gross, res.BpjsEmployeeTotal, res.BpjsEmployerTotal,
			res.Tax, deductions, net, w.bankName, w.bankAccount, w.bankAccountName, string(snapshotBytes)).Scan(&itemID); err != nil {
			return nil, fmt.Errorf("failed to insert payroll item: %w", err)
		}

		insertComp := func(code, name, ctype string, amount float64) error {
			if amount == 0 {
				return nil
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO hr.payroll_item_components (company_id, payroll_item_id, component_code, component_name, component_type, amount)
				VALUES ($1,$2,$3,$4,$5,$6)`, companyID, itemID, code, name, ctype, round2(amount))
			return err
		}
		for _, e := range earnings {
			if err := insertComp(e.Code, e.Name, "earning", e.Amount); err != nil {
				return nil, err
			}
		}
		for _, d := range deductionComps {
			if err := insertComp(d.code, d.name, "deduction", d.amount); err != nil {
				return nil, err
			}
		}
		if err := insertComp("PPH21", "PPh 21", "tax", res.Tax); err != nil {
			return nil, err
		}
		if err := insertComp("BPJS-KES-EMP", "BPJS Kesehatan (Karyawan)", "bpjs_employee", res.BpjsKesehatanEmp); err != nil {
			return nil, err
		}
		if err := insertComp("BPJS-JHT-EMP", "BPJS JHT (Karyawan)", "bpjs_employee", res.BpjsJHTEmp); err != nil {
			return nil, err
		}
		if err := insertComp("BPJS-JP-EMP", "BPJS JP (Karyawan)", "bpjs_employee", res.BpjsJPEmp); err != nil {
			return nil, err
		}
		if err := insertComp("BPJS-KES-ER", "BPJS Kesehatan (Perusahaan)", "bpjs_employer", res.BpjsKesehatanEr); err != nil {
			return nil, err
		}
		if err := insertComp("BPJS-JHT-ER", "BPJS JHT (Perusahaan)", "bpjs_employer", res.BpjsJHTEr); err != nil {
			return nil, err
		}
		if err := insertComp("BPJS-JP-ER", "BPJS JP (Perusahaan)", "bpjs_employer", res.BpjsJPEr); err != nil {
			return nil, err
		}

		totalGross += res.Gross
		totalDeductions += deductions
		totalTax += res.Tax
		totalBpjsEmp += res.BpjsEmployeeTotal
		totalBpjsEr += res.BpjsEmployerTotal
		totalNet += net
	}

	if _, err := tx.Exec(ctx, `
		UPDATE hr.payroll_runs
		SET status='calculated', total_gross=$1, total_deductions=$2, total_tax=$3,
		    total_bpjs_employee=$4, total_bpjs_employer=$5, total_net=$6,
		    calculated_at=NOW(), updated_at=NOW()
		WHERE id=$7 AND company_id=$8`,
		round2(totalGross), round2(totalDeductions), round2(totalTax),
		round2(totalBpjsEmp), round2(totalBpjsEr), round2(totalNet), runID, companyID); err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.payroll_runs", int64(runID), "calculate",
		map[string]any{"status": status}, map[string]any{"status": "calculated", "total_net": round2(totalNet), "workers": len(workers)}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetPayrollRun(ctx, runID)
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func (r *HRRepo) ApprovePayrollRun(ctx context.Context, runID, actorUserID int) (*model.PayrollRun, error) {
	companyID := tenant.CompanyID(ctx)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var period, status string
	if err := tx.QueryRow(ctx, `SELECT period, status FROM hr.payroll_runs WHERE id=$1 AND company_id=$2 FOR UPDATE`, runID, companyID).Scan(&period, &status); err != nil {
		return nil, err
	}
	if status != "calculated" {
		return nil, errors.New("payroll run must be calculated before approval")
	}
	if _, err := tx.Exec(ctx, `UPDATE hr.payroll_runs SET status='approved', approved_by=$1, approved_at=NOW(), updated_at=NOW() WHERE id=$2 AND company_id=$3`, actorUserID, runID, companyID); err != nil {
		return nil, err
	}
	if err := r.writeOutbox(ctx, tx, "payroll.run.approved", "payroll_run", int64(runID), map[string]any{
		"payroll_run_id": runID, "period": period, "company_id": companyID, "tenant_id": companyID,
	}); err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.payroll_runs", int64(runID), "approve",
		map[string]any{"status": status}, map[string]any{"status": "approved"}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetPayrollRun(ctx, runID)
}

func (r *HRRepo) GetPayrollItems(ctx context.Context, runID int) ([]model.PayrollItem, error) {
	companyID := tenant.CompanyID(ctx)
	rows, err := r.db.Query(ctx, `
		SELECT i.id, i.payroll_run_id, i.worker_id, w.worker_no, w.full_name,
		       i.gross::float8, i.bpjs_employee::float8, i.bpjs_employer::float8, i.tax::float8,
		       i.total_deductions::float8, i.net::float8,
		       COALESCE(i.bank_name,''), COALESCE(i.bank_account,''), COALESCE(i.bank_account_name,'')
		FROM hr.payroll_items i
		JOIN hr.workers w ON w.id=i.worker_id AND w.company_id=i.company_id
		WHERE i.company_id=$1 AND i.payroll_run_id=$2 ORDER BY i.id`, companyID, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.PayrollItem, 0)
	for rows.Next() {
		var it model.PayrollItem
		if err := rows.Scan(&it.ID, &it.PayrollRunID, &it.WorkerID, &it.WorkerNo, &it.WorkerName,
			&it.Gross, &it.BpjsEmployee, &it.BpjsEmployer, &it.Tax, &it.TotalDeductions, &it.Net,
			&it.BankName, &it.BankAccount, &it.BankAccountName); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for idx := range items {
		comps, err := r.payrollItemComponents(ctx, companyID, items[idx].ID)
		if err != nil {
			return nil, err
		}
		items[idx].Components = comps
	}
	return items, nil
}

func (r *HRRepo) payrollItemComponents(ctx context.Context, companyID, itemID int) ([]model.PayrollItemComponent, error) {
	rows, err := r.db.Query(ctx, `
		SELECT component_code, component_name, component_type, amount::float8
		FROM hr.payroll_item_components
		WHERE company_id=$1 AND payroll_item_id=$2 ORDER BY id`, companyID, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.PayrollItemComponent, 0)
	for rows.Next() {
		var c model.PayrollItemComponent
		if err := rows.Scan(&c.ComponentCode, &c.ComponentName, &c.ComponentType, &c.Amount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *HRRepo) DisbursePayrollRun(ctx context.Context, runID, actorUserID int) (*model.PayrollDisbursement, error) {
	companyID := tenant.CompanyID(ctx)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var period, status, companyCode, companyName string
	if err := tx.QueryRow(ctx, `
		SELECT r.period, r.status, c.code, c.name
		FROM hr.payroll_runs r JOIN erp.companies c ON c.id=r.company_id
		WHERE r.id=$1 AND r.company_id=$2 FOR UPDATE OF r`, runID, companyID).Scan(&period, &status, &companyCode, &companyName); err != nil {
		return nil, err
	}
	if status == "paid" {
		return nil, errors.New("payroll run already paid")
	}
	if status != "approved" {
		return nil, errors.New("payroll run must be approved before disbursement")
	}

	itemRows, err := tx.Query(ctx, `
		SELECT i.id, i.worker_id, w.worker_no, w.full_name, w.user_id,
		       i.net::float8, COALESCE(i.bank_name,''), COALESCE(i.bank_account,''), COALESCE(i.bank_account_name,'')
		FROM hr.payroll_items i
		JOIN hr.workers w ON w.id=i.worker_id AND w.company_id=i.company_id
		WHERE i.company_id=$1 AND i.payroll_run_id=$2 ORDER BY i.id`, companyID, runID)
	if err != nil {
		return nil, err
	}
	type payItem struct {
		id, workerID      int
		userID            *int
		workerNo, name    string
		net               float64
		bankName, account string
		accountName       string
	}
	var items []payItem
	for itemRows.Next() {
		var it payItem
		if err := itemRows.Scan(&it.id, &it.workerID, &it.workerNo, &it.name, &it.userID,
			&it.net, &it.bankName, &it.account, &it.accountName); err != nil {
			itemRows.Close()
			return nil, err
		}
		items = append(items, it)
	}
	itemRows.Close()
	if err := itemRows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, errors.New("payroll run has no items")
	}

	batchRef := fmt.Sprintf("SIM-%s-R%d", period, runID)
	for _, it := range items {
		payslipNumber := fmt.Sprintf("PS-%s-%d", period, it.workerID)
		if _, err := tx.Exec(ctx, `
			INSERT INTO hr.payslips (company_id, payroll_item_id, payslip_number, published_at)
			VALUES ($1,$2,$3,NOW()) ON CONFLICT (payroll_item_id) DO NOTHING`,
			companyID, it.id, payslipNumber); err != nil {
			return nil, err
		}
		msg := fmt.Sprintf("Slip gaji periode %s sudah tersedia. Status pembayaran: SIMULASI (bukan transfer nyata).", period)
		if err := r.writeNotification(ctx, tx, it.userID, "Slip gaji "+period, msg, "/ess/payslips"); err != nil {
			return nil, err
		}
	}

	// Bank export CSV - dummy/simulated, tidak dikirim ke bank.
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"SIMULATION_STATUS", "BATCH_REFERENCE", "COMPANY_CODE", "COMPANY_NAME", "BANK_NAME", "ACCOUNT_NUMBER", "ACCOUNT_NAME", "WORKER_NO", "WORKER_NAME", "AMOUNT", "CURRENCY", "PERIOD", "NOTE"})
	for _, it := range items {
		_ = w.Write([]string{
			"SIMULATED", batchRef, companyCode, companyName, it.bankName, it.account, it.accountName,
			it.workerNo, it.name, strconv.FormatFloat(it.net, 'f', 2, 64), "IDR", period,
			"SIMULATED BANK EXPORT - NOT A REAL BANK INSTRUCTION",
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}

	var runNet float64
	if err := tx.QueryRow(ctx, `SELECT total_net::float8 FROM hr.payroll_runs WHERE id=$1 AND company_id=$2`, runID, companyID).Scan(&runNet); err != nil {
		return nil, err
	}
	filename := fmt.Sprintf("bank-export-%s-SIMULATED.csv", period)
	var disbID int
	var createdAt time.Time
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.payroll_disbursements (company_id, payroll_run_id, filename, format, is_simulated, content, total_amount, created_by)
		VALUES ($1,$2,$3,'csv',TRUE,$4,$5,$6) RETURNING id, created_at`,
		companyID, runID, filename, buf.String(), runNet, actorUserID).Scan(&disbID, &createdAt); err != nil {
		return nil, fmt.Errorf("failed to save simulated bank export: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE hr.payroll_runs SET status='paid', paid_at=NOW(), disbursement_reference=$1, updated_at=NOW()
		WHERE id=$2 AND company_id=$3`, batchRef, runID, companyID); err != nil {
		return nil, err
	}
	if err := r.writeOutbox(ctx, tx, "payroll.run.completed", "payroll_run", int64(runID), map[string]any{
		"payroll_run_id": runID, "period": period, "total_net": runNet,
		"disbursement_reference": batchRef, "is_simulated_bank_export": true,
		"company_id": companyID, "tenant_id": companyID,
	}); err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.payroll_runs", int64(runID), "disburse",
		map[string]any{"status": status}, map[string]any{"status": "paid", "disbursement_reference": batchRef, "is_simulated": true}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &model.PayrollDisbursement{
		ID: disbID, PayrollRunID: runID, Filename: filename, Format: "csv", IsSimulated: true,
		Content: buf.String(), TotalAmount: runNet,
		Warning:   "SIMULASI: File ini dibuat dengan data dummy dan TIDAK dikirim ke bank. Jangan gunakan untuk transfer nyata.",
		CreatedAt: createdAt,
	}, nil
}

func (r *HRRepo) GetDisbursement(ctx context.Context, runID int) (*model.PayrollDisbursement, error) {
	companyID := tenant.CompanyID(ctx)
	var d model.PayrollDisbursement
	err := r.db.QueryRow(ctx, `
		SELECT id, payroll_run_id, filename, format, is_simulated, content, total_amount::float8, created_at
		FROM hr.payroll_disbursements WHERE company_id=$1 AND payroll_run_id=$2 ORDER BY id DESC LIMIT 1`, companyID, runID).Scan(
		&d.ID, &d.PayrollRunID, &d.Filename, &d.Format, &d.IsSimulated, &d.Content, &d.TotalAmount, &d.CreatedAt)
	if err != nil {
		return nil, err
	}
	if d.IsSimulated {
		d.Warning = "SIMULASI: File ini dibuat dengan data dummy dan TIDAK dikirim ke bank. Jangan gunakan untuk transfer nyata."
	}
	return &d, nil
}

// ---------- PAYSLIPS ----------

func (r *HRRepo) ListPayslips(ctx context.Context, workerID, page, perPage int) ([]model.Payslip, int, error) {
	companyID := tenant.CompanyID(ctx)
	if page < 1 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	where := ` WHERE p.company_id=$1 AND ($2=0 OR i.worker_id=$2)`
	var total int
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM hr.payslips p
		JOIN hr.payroll_items i ON i.id=p.payroll_item_id AND i.company_id=p.company_id`+where, companyID, workerID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.payroll_item_id, p.payslip_number, r.period, i.worker_id, w.worker_no, w.full_name,
		       i.gross::float8, i.net::float8, p.published_at, p.viewed_at
		FROM hr.payslips p
		JOIN hr.payroll_items i ON i.id=p.payroll_item_id AND i.company_id=p.company_id
		JOIN hr.payroll_runs r ON r.id=i.payroll_run_id AND r.company_id=p.company_id
		JOIN hr.workers w ON w.id=i.worker_id AND w.company_id=p.company_id`+where+`
		ORDER BY p.published_at DESC, p.id DESC LIMIT $3 OFFSET $4`, companyID, workerID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Payslip, 0)
	for rows.Next() {
		var p model.Payslip
		if err := rows.Scan(&p.ID, &p.PayrollItemID, &p.PayslipNumber, &p.Period, &p.WorkerID, &p.WorkerNo, &p.WorkerName,
			&p.Gross, &p.Net, &p.PublishedAt, &p.ViewedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) GetPayslip(ctx context.Context, id, restrictWorkerID int) (*model.Payslip, error) {
	return r.getPayslip(ctx, id, restrictWorkerID, true)
}

func (r *HRRepo) getPayslip(ctx context.Context, id, restrictWorkerID int, markViewed bool) (*model.Payslip, error) {
	companyID := tenant.CompanyID(ctx)
	var p model.Payslip
	err := r.db.QueryRow(ctx, `
		SELECT p.id, p.payroll_item_id, p.payslip_number, r.period, i.worker_id, w.worker_no, w.full_name,
		       i.gross::float8, i.net::float8, p.published_at, p.viewed_at
		FROM hr.payslips p
		JOIN hr.payroll_items i ON i.id=p.payroll_item_id AND i.company_id=p.company_id
		JOIN hr.payroll_runs r ON r.id=i.payroll_run_id AND r.company_id=p.company_id
		JOIN hr.workers w ON w.id=i.worker_id AND w.company_id=p.company_id
		WHERE p.id=$1 AND p.company_id=$2 AND ($3=0 OR i.worker_id=$3)`, id, companyID, restrictWorkerID).Scan(
		&p.ID, &p.PayrollItemID, &p.PayslipNumber, &p.Period, &p.WorkerID, &p.WorkerNo, &p.WorkerName,
		&p.Gross, &p.Net, &p.PublishedAt, &p.ViewedAt)
	if err != nil {
		return nil, err
	}
	comps, err := r.payrollItemComponents(ctx, companyID, p.PayrollItemID)
	if err != nil {
		return nil, err
	}
	p.Components = comps
	if markViewed && p.ViewedAt == nil {
		_, _ = r.db.Exec(ctx, `UPDATE hr.payslips SET viewed_at=NOW() WHERE id=$1 AND company_id=$2`, p.ID, companyID)
		now := time.Now()
		p.ViewedAt = &now
	}
	return &p, nil
}

func (r *HRRepo) LatestPayslip(ctx context.Context, workerID int) (*model.Payslip, error) {
	list, _, err := r.ListPayslips(ctx, workerID, 1, 1)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, pgx.ErrNoRows
	}
	return r.getPayslip(ctx, list[0].ID, workerID, false)
}
