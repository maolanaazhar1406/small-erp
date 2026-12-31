package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/tenant"
)

type HRRepo struct {
	db *pgxpool.Pool
}

func NewHRRepo(db *pgxpool.Pool) *HRRepo {
	return &HRRepo{db: db}
}

func datePtr(s string) *string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return &s
}

func (r *HRRepo) writeOutbox(ctx context.Context, tx pgx.Tx, eventType, aggregateType string, aggregateID int64, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	companyID := tenant.CompanyID(ctx)
	_, err = tx.Exec(ctx, `
		INSERT INTO hr.outbox_events (company_id, event_type, aggregate_type, aggregate_id, payload)
		VALUES ($1, $2, $3, $4, $5::jsonb)`,
		companyID, eventType, aggregateType, aggregateID, string(raw))
	return err
}

func (r *HRRepo) writeNotification(ctx context.Context, tx pgx.Tx, userID *int, title, message, link string) error {
	if userID == nil || *userID <= 0 {
		return nil
	}
	companyID := tenant.CompanyID(ctx)
	_, err := tx.Exec(ctx, `
		INSERT INTO hr.notifications (company_id, user_id, title, message, link)
		VALUES ($1, $2, $3, $4, $5)`,
		companyID, *userID, title, message, link)
	return err
}

func (r *HRRepo) writeAudit(ctx context.Context, tx pgx.Tx, userID int, tableName string, recordID int64, action string, before, after any) error {
	companyID := tenant.CompanyID(ctx)
	var beforeJSON, afterJSON []byte
	var err error
	if before != nil {
		beforeJSON, err = json.Marshal(before)
		if err != nil {
			return err
		}
	}
	if after != nil {
		afterJSON, err = json.Marshal(after)
		if err != nil {
			return err
		}
	}
	var uid *int
	if userID > 0 {
		uid = &userID
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO hr.audit_changes (company_id, user_id, table_name, record_id, action, before_data, after_data)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb)`,
		companyID, uid, tableName, recordID, action, nullableJSON(beforeJSON), nullableJSON(afterJSON))
	return err
}

func nullableJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

// ---------- DEPARTMENTS ----------

func (r *HRRepo) ListDepartments(ctx context.Context, page, perPage int, q string) ([]model.Department, int, error) {
	companyID := tenant.CompanyID(ctx)
	var total int
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM hr.departments
		WHERE company_id = $2
		  AND ($1 = '' OR code ILIKE '%' || $1 || '%' OR name ILIKE '%' || $1 || '%')`,
		q, companyID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT d.id, d.code, d.name, d.parent_id, COALESCE(p.name,''), d.is_active, d.created_at, d.updated_at
		FROM hr.departments d
		LEFT JOIN hr.departments p ON p.id = d.parent_id AND p.company_id = d.company_id
		WHERE d.company_id = $4
		  AND ($1 = '' OR d.code ILIKE '%' || $1 || '%' OR d.name ILIKE '%' || $1 || '%')
		ORDER BY d.id LIMIT $2 OFFSET $3`, q, perPage, (page-1)*perPage, companyID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Department, 0)
	for rows.Next() {
		var d model.Department
		var parentID *int
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &parentID, &d.ParentName, &d.IsActive, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, 0, err
		}
		d.ParentID = parentID
		out = append(out, d)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) GetDepartment(ctx context.Context, id int) (*model.Department, error) {
	companyID := tenant.CompanyID(ctx)
	var d model.Department
	var parentID *int
	err := r.db.QueryRow(ctx, `
		SELECT d.id, d.code, d.name, d.parent_id, COALESCE(p.name,''), d.is_active, d.created_at, d.updated_at
		FROM hr.departments d
		LEFT JOIN hr.departments p ON p.id = d.parent_id AND p.company_id = d.company_id
		WHERE d.id = $1 AND d.company_id = $2`, id, companyID).Scan(
		&d.ID, &d.Code, &d.Name, &parentID, &d.ParentName, &d.IsActive, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	d.ParentID = parentID
	return &d, nil
}

func (r *HRRepo) CreateDepartment(ctx context.Context, req model.DepartmentRequest) (*model.Department, error) {
	companyID := tenant.CompanyID(ctx)
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var id int
	err := r.db.QueryRow(ctx, `
		INSERT INTO hr.departments (company_id, parent_id, code, name, is_active)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		companyID, req.ParentID, req.Code, req.Name, isActive).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create department: %w", err)
	}
	return r.GetDepartment(ctx, id)
}

func (r *HRRepo) UpdateDepartment(ctx context.Context, id int, req model.DepartmentRequest) (*model.Department, error) {
	companyID := tenant.CompanyID(ctx)
	existing, err := r.GetDepartment(ctx, id)
	if err != nil {
		return nil, err
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE hr.departments
		SET parent_id = $1, code = $2, name = $3, is_active = $4, updated_at = NOW()
		WHERE id = $5 AND company_id = $6`,
		req.ParentID, req.Code, req.Name, isActive, id, companyID)
	if err != nil {
		return nil, fmt.Errorf("failed to update department: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	return r.GetDepartment(ctx, id)
}

func (r *HRRepo) DeleteDepartment(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.departments WHERE id = $1 AND company_id = $2`, id, companyID)
	if err != nil {
		return fmt.Errorf("failed to delete department: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ---------- JOBS ----------

func (r *HRRepo) ListJobs(ctx context.Context, page, perPage int, q string) ([]model.Job, int, error) {
	companyID := tenant.CompanyID(ctx)
	var total int
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM hr.jobs WHERE company_id = $2
		  AND ($1 = '' OR title ILIKE '%' || $1 || '%' OR COALESCE(grade,'') ILIKE '%' || $1 || '%')`,
		q, companyID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, title, job_level, COALESCE(grade,''), is_active, created_at, updated_at
		FROM hr.jobs WHERE company_id = $4
		  AND ($1 = '' OR title ILIKE '%' || $1 || '%' OR COALESCE(grade,'') ILIKE '%' || $1 || '%')
		ORDER BY id LIMIT $2 OFFSET $3`, q, perPage, (page-1)*perPage, companyID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Job, 0)
	for rows.Next() {
		var j model.Job
		if err := rows.Scan(&j.ID, &j.Title, &j.JobLevel, &j.Grade, &j.IsActive, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, j)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) GetJob(ctx context.Context, id int) (*model.Job, error) {
	companyID := tenant.CompanyID(ctx)
	var j model.Job
	err := r.db.QueryRow(ctx, `
		SELECT id, title, job_level, COALESCE(grade,''), is_active, created_at, updated_at
		FROM hr.jobs WHERE id = $1 AND company_id = $2`, id, companyID).Scan(
		&j.ID, &j.Title, &j.JobLevel, &j.Grade, &j.IsActive, &j.CreatedAt, &j.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &j, nil
}

func (r *HRRepo) CreateJob(ctx context.Context, req model.JobRequest) (*model.Job, error) {
	companyID := tenant.CompanyID(ctx)
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if req.JobLevel <= 0 {
		req.JobLevel = 1
	}
	var id int
	err := r.db.QueryRow(ctx, `
		INSERT INTO hr.jobs (company_id, title, job_level, grade, is_active)
		VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		companyID, req.Title, req.JobLevel, req.Grade, isActive).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create job: %w", err)
	}
	return r.GetJob(ctx, id)
}

func (r *HRRepo) UpdateJob(ctx context.Context, id int, req model.JobRequest) (*model.Job, error) {
	companyID := tenant.CompanyID(ctx)
	existing, err := r.GetJob(ctx, id)
	if err != nil {
		return nil, err
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if req.JobLevel <= 0 {
		req.JobLevel = existing.JobLevel
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE hr.jobs SET title=$1, job_level=$2, grade=$3, is_active=$4, updated_at=NOW()
		WHERE id=$5 AND company_id=$6`,
		req.Title, req.JobLevel, req.Grade, isActive, id, companyID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	return r.GetJob(ctx, id)
}

func (r *HRRepo) DeleteJob(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.jobs WHERE id = $1 AND company_id = $2`, id, companyID)
	if err != nil {
		return fmt.Errorf("failed to delete job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ---------- LOCATIONS ----------

func (r *HRRepo) ListLocations(ctx context.Context) ([]model.Location, error) {
	companyID := tenant.CompanyID(ctx)
	rows, err := r.db.Query(ctx, `
		SELECT id, name, COALESCE(address,''), is_active, created_at, updated_at
		FROM hr.locations WHERE company_id = $1 ORDER BY id`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Location, 0)
	for rows.Next() {
		var l model.Location
		if err := rows.Scan(&l.ID, &l.Name, &l.Address, &l.IsActive, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *HRRepo) GetLocation(ctx context.Context, id int) (*model.Location, error) {
	companyID := tenant.CompanyID(ctx)
	var l model.Location
	err := r.db.QueryRow(ctx, `
		SELECT id, name, COALESCE(address,''), is_active, created_at, updated_at
		FROM hr.locations WHERE id=$1 AND company_id=$2`, id, companyID).Scan(
		&l.ID, &l.Name, &l.Address, &l.IsActive, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *HRRepo) CreateLocation(ctx context.Context, req model.LocationRequest) (*model.Location, error) {
	companyID := tenant.CompanyID(ctx)
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if req.Name == "" {
		return nil, errors.New("name is required")
	}
	var id int
	if err := r.db.QueryRow(ctx, `
		INSERT INTO hr.locations (company_id, name, address, is_active)
		VALUES ($1,$2,$3,$4) RETURNING id`, companyID, req.Name, req.Address, isActive).Scan(&id); err != nil {
		return nil, fmt.Errorf("failed to create location: %w", err)
	}
	return r.GetLocation(ctx, id)
}

func (r *HRRepo) UpdateLocation(ctx context.Context, id int, req model.LocationRequest) (*model.Location, error) {
	companyID := tenant.CompanyID(ctx)
	existing, err := r.GetLocation(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name == "" {
		req.Name = existing.Name
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if _, err := r.db.Exec(ctx, `
		UPDATE hr.locations SET name=$1, address=$2, is_active=$3, updated_at=NOW()
		WHERE id=$4 AND company_id=$5`, req.Name, req.Address, isActive, id, companyID); err != nil {
		return nil, err
	}
	return r.GetLocation(ctx, id)
}

func (r *HRRepo) DeleteLocation(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.locations WHERE id=$1 AND company_id=$2`, id, companyID)
	if err != nil {
		return fmt.Errorf("failed to delete location: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ---------- SHIFTS ----------

func (r *HRRepo) ListShifts(ctx context.Context, page, perPage int, q string) ([]model.Shift, int, error) {
	companyID := tenant.CompanyID(ctx)
	var total int
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM hr.shifts WHERE company_id = $2
		  AND ($1 = '' OR name ILIKE '%' || $1 || '%')`, q, companyID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, name, to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI'),
		       cross_midnight, break_minutes, is_active, created_at, updated_at
		FROM hr.shifts WHERE company_id = $4
		  AND ($1 = '' OR name ILIKE '%' || $1 || '%')
		ORDER BY id LIMIT $2 OFFSET $3`, q, perPage, (page-1)*perPage, companyID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Shift, 0)
	for rows.Next() {
		var s model.Shift
		if err := rows.Scan(&s.ID, &s.Name, &s.StartTime, &s.EndTime, &s.CrossMidnight, &s.BreakMinutes, &s.IsActive, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) GetShift(ctx context.Context, id int) (*model.Shift, error) {
	companyID := tenant.CompanyID(ctx)
	var s model.Shift
	err := r.db.QueryRow(ctx, `
		SELECT id, name, to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI'),
		       cross_midnight, break_minutes, is_active, created_at, updated_at
		FROM hr.shifts WHERE id=$1 AND company_id=$2`, id, companyID).Scan(
		&s.ID, &s.Name, &s.StartTime, &s.EndTime, &s.CrossMidnight, &s.BreakMinutes, &s.IsActive, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *HRRepo) CreateShift(ctx context.Context, req model.ShiftRequest) (*model.Shift, error) {
	companyID := tenant.CompanyID(ctx)
	if req.StartTime == "" {
		req.StartTime = "08:00"
	}
	if req.EndTime == "" {
		req.EndTime = "17:00"
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	var id int
	err := r.db.QueryRow(ctx, `
		INSERT INTO hr.shifts (company_id, name, start_time, end_time, cross_midnight, break_minutes, is_active)
		VALUES ($1,$2,$3::time,$4::time,$5,$6,$7) RETURNING id`,
		companyID, req.Name, req.StartTime, req.EndTime, req.CrossMidnight, req.BreakMinutes, isActive).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create shift: %w", err)
	}
	return r.GetShift(ctx, id)
}

func (r *HRRepo) UpdateShift(ctx context.Context, id int, req model.ShiftRequest) (*model.Shift, error) {
	companyID := tenant.CompanyID(ctx)
	existing, err := r.GetShift(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.StartTime == "" {
		req.StartTime = existing.StartTime
	}
	if req.EndTime == "" {
		req.EndTime = existing.EndTime
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE hr.shifts SET name=$1, start_time=$2::time, end_time=$3::time,
		       cross_midnight=$4, break_minutes=$5, is_active=$6, updated_at=NOW()
		WHERE id=$7 AND company_id=$8`,
		req.Name, req.StartTime, req.EndTime, req.CrossMidnight, req.BreakMinutes, isActive, id, companyID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	return r.GetShift(ctx, id)
}

func (r *HRRepo) DeleteShift(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.shifts WHERE id=$1 AND company_id=$2`, id, companyID)
	if err != nil {
		return fmt.Errorf("failed to delete shift: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ---------- WORKERS ----------

const workerSelect = `
	SELECT w.id, w.user_id, w.worker_no, w.full_name, COALESCE(w.nik,''), COALESCE(w.npwp,''),
	       w.tax_status, COALESCE(w.contact,''), COALESCE(w.address,''),
	       COALESCE(w.bank_name,''), COALESCE(w.bank_account,''), COALESCE(w.bank_account_name,''),
	       to_char(w.join_date,'YYYY-MM-DD'), COALESCE(to_char(w.exit_date,'YYYY-MM-DD'),''),
	       w.status, COALESCE(a.department_name,''), COALESCE(a.job_title,''),
	       w.created_at, w.updated_at
	FROM hr.workers w
	LEFT JOIN LATERAL (
		SELECT d.name AS department_name, j.title AS job_title
		FROM hr.assignments asn
		LEFT JOIN hr.departments d ON d.id = asn.department_id
		LEFT JOIN hr.jobs j ON j.id = asn.job_id
		WHERE asn.worker_id = w.id AND asn.company_id = w.company_id AND asn.is_primary = TRUE
		ORDER BY asn.start_date DESC, asn.id DESC LIMIT 1
	) a ON TRUE`

func scanWorker(row pgx.Row) (*model.Worker, error) {
	var w model.Worker
	var userID *int
	var exitDate string
	if err := row.Scan(&w.ID, &userID, &w.WorkerNo, &w.FullName, &w.NIK, &w.NPWP,
		&w.TaxStatus, &w.Contact, &w.Address,
		&w.BankName, &w.BankAccount, &w.BankAccountName,
		&w.JoinDate, &exitDate, &w.Status, &w.DepartmentName, &w.JobTitle,
		&w.CreatedAt, &w.UpdatedAt); err != nil {
		return nil, err
	}
	w.UserID = userID
	w.ExitDate = datePtr(exitDate)
	return &w, nil
}

func (r *HRRepo) ListWorkers(ctx context.Context, page, perPage int, q string) ([]model.Worker, int, error) {
	companyID := tenant.CompanyID(ctx)
	var total int
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM hr.workers WHERE company_id = $2
		  AND ($1 = '' OR worker_no ILIKE '%' || $1 || '%' OR full_name ILIKE '%' || $1 || '%'
		       OR COALESCE(nik,'') ILIKE '%' || $1 || '%')`, q, companyID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, workerSelect+`
		WHERE w.company_id = $4
		  AND ($1 = '' OR w.worker_no ILIKE '%' || $1 || '%' OR w.full_name ILIKE '%' || $1 || '%'
		       OR COALESCE(w.nik,'') ILIKE '%' || $1 || '%')
		ORDER BY w.id LIMIT $2 OFFSET $3`, q, perPage, (page-1)*perPage, companyID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Worker, 0)
	for rows.Next() {
		w, err := scanWorker(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *w)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) GetWorker(ctx context.Context, id int) (*model.Worker, error) {
	companyID := tenant.CompanyID(ctx)
	return scanWorker(r.db.QueryRow(ctx, workerSelect+` WHERE w.id = $1 AND w.company_id = $2`, id, companyID))
}

func (r *HRRepo) CreateWorker(ctx context.Context, req model.WorkerRequest, actorUserID int) (*model.Worker, error) {
	companyID := tenant.CompanyID(ctx)
	if req.TaxStatus == "" {
		req.TaxStatus = "TK/0"
	}
	if req.Status == "" {
		req.Status = "active"
	}
	if req.JoinDate == "" {
		req.JoinDate = time.Now().Format("2006-01-02")
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var id int
	err = tx.QueryRow(ctx, `
		INSERT INTO hr.workers (company_id, user_id, worker_no, full_name, nik, npwp, tax_status,
		    contact, address, bank_name, bank_account, bank_account_name, join_date, exit_date, status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::date,NULLIF($14,'')::date,$15)
		RETURNING id`,
		companyID, req.UserID, req.WorkerNo, req.FullName, req.NIK, req.NPWP, req.TaxStatus,
		req.Contact, req.Address, req.BankName, req.BankAccount, req.BankAccountName,
		req.JoinDate, req.ExitDate, req.Status).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create worker: %w", err)
	}

	if req.DepartmentID != nil || req.JobID != nil || req.LocationID != nil || req.ManagerID != nil {
		empType := req.EmploymentType
		if empType == "" {
			empType = "permanent"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO hr.assignments (company_id, worker_id, department_id, job_id, manager_id, location_id, employment_type, start_date, is_primary)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date,TRUE)`,
			companyID, id, req.DepartmentID, req.JobID, req.ManagerID, req.LocationID, empType, req.JoinDate); err != nil {
			return nil, fmt.Errorf("failed to create initial assignment: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetWorker(ctx, id)
}

func (r *HRRepo) UpdateWorker(ctx context.Context, id int, req model.WorkerRequest, actorUserID int) (*model.Worker, error) {
	companyID := tenant.CompanyID(ctx)
	existing, err := r.GetWorker(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.TaxStatus == "" {
		req.TaxStatus = existing.TaxStatus
	}
	if req.Status == "" {
		req.Status = existing.Status
	}
	if req.JoinDate == "" {
		req.JoinDate = existing.JoinDate
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE hr.workers SET user_id=$1, worker_no=$2, full_name=$3, nik=$4, npwp=$5, tax_status=$6,
		    contact=$7, address=$8, bank_name=$9, bank_account=$10, bank_account_name=$11,
		    join_date=$12::date, exit_date=NULLIF($13,'')::date, status=$14, updated_at=NOW()
		WHERE id=$15 AND company_id=$16`,
		req.UserID, req.WorkerNo, req.FullName, req.NIK, req.NPWP, req.TaxStatus,
		req.Contact, req.Address, req.BankName, req.BankAccount, req.BankAccountName,
		req.JoinDate, req.ExitDate, req.Status, id, companyID)
	if err != nil {
		return nil, fmt.Errorf("failed to update worker: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.workers", int64(id), "update", existing, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetWorker(ctx, id)
}

func (r *HRRepo) DeleteWorker(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.workers WHERE id=$1 AND company_id=$2`, id, companyID)
	if err != nil {
		return fmt.Errorf("failed to delete worker: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *HRRepo) FindWorkerByUser(ctx context.Context, userID int) (*model.Worker, error) {
	companyID := tenant.CompanyID(ctx)
	return scanWorker(r.db.QueryRow(ctx, workerSelect+`
		WHERE w.company_id = $2 AND w.user_id = $1 AND w.status <> 'terminated'
		ORDER BY w.id LIMIT 1`, userID, companyID))
}

// ---------- ASSIGNMENTS ----------

const assignmentSelect = `
	SELECT a.id, a.worker_id, a.department_id, COALESCE(d.name,''), a.job_id, COALESCE(j.title,''),
	       a.manager_id, COALESCE(mw.full_name,''), a.location_id, COALESCE(l.name,''),
	       a.employment_type, to_char(a.start_date,'YYYY-MM-DD'), COALESCE(to_char(a.end_date,'YYYY-MM-DD'),''),
	       a.is_primary, a.created_at, a.updated_at
	FROM hr.assignments a
	LEFT JOIN hr.departments d ON d.id = a.department_id
	LEFT JOIN hr.jobs j ON j.id = a.job_id
	LEFT JOIN hr.workers mw ON mw.id = a.manager_id
	LEFT JOIN hr.locations l ON l.id = a.location_id`

func scanAssignment(row pgx.Row) (*model.Assignment, error) {
	var a model.Assignment
	var endDate string
	if err := row.Scan(&a.ID, &a.WorkerID, &a.DepartmentID, &a.DepartmentName, &a.JobID, &a.JobTitle,
		&a.ManagerID, &a.ManagerName, &a.LocationID, &a.LocationName,
		&a.EmploymentType, &a.StartDate, &endDate, &a.IsPrimary, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	a.EndDate = datePtr(endDate)
	return &a, nil
}

func (r *HRRepo) ListAssignments(ctx context.Context, workerID int) ([]model.Assignment, error) {
	companyID := tenant.CompanyID(ctx)
	rows, err := r.db.Query(ctx, assignmentSelect+`
		WHERE a.company_id = $2 AND a.worker_id = $1
		ORDER BY a.start_date DESC, a.id DESC`, workerID, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Assignment, 0)
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *HRRepo) GetActiveAssignment(ctx context.Context, workerID int) (*model.Assignment, error) {
	companyID := tenant.CompanyID(ctx)
	return scanAssignment(r.db.QueryRow(ctx, assignmentSelect+`
		WHERE a.company_id = $2 AND a.worker_id = $1
		  AND a.start_date <= CURRENT_DATE AND (a.end_date IS NULL OR a.end_date >= CURRENT_DATE)
		ORDER BY a.is_primary DESC, a.start_date DESC, a.id DESC LIMIT 1`, workerID, companyID))
}

func (r *HRRepo) CreateAssignment(ctx context.Context, workerID int, req model.CreateAssignmentRequest, actorUserID int) (*model.Assignment, error) {
	companyID := tenant.CompanyID(ctx)
	worker, err := r.GetWorker(ctx, workerID)
	if err != nil {
		return nil, err
	}
	if req.StartDate == "" {
		return nil, errors.New("start_date is required")
	}
	isPrimary := true
	if req.IsPrimary != nil {
		isPrimary = *req.IsPrimary
	}
	empType := req.EmploymentType
	if empType == "" {
		empType = "permanent"
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if isPrimary {
		// Tutup assignment primary terbuka sebelumnya pada H-1 (effective-dated, bukan overwrite).
		_, err = tx.Exec(ctx, `
			UPDATE hr.assignments
			SET end_date = ($1::date - INTERVAL '1 day')::date, updated_at = NOW()
			WHERE company_id = $2 AND worker_id = $3 AND is_primary = TRUE
			  AND end_date IS NULL AND start_date < $1::date`,
			req.StartDate, companyID, workerID)
		if err != nil {
			return nil, err
		}
		var overlap int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM hr.assignments
			WHERE company_id = $1 AND worker_id = $2 AND is_primary = TRUE
			  AND start_date <= COALESCE(NULLIF($4,'')::date, 'infinity'::date)
			  AND COALESCE(end_date, 'infinity'::date) >= $3::date`,
			companyID, workerID, req.StartDate, req.EndDate).Scan(&overlap); err != nil {
			return nil, err
		}
		if overlap > 0 {
			return nil, fmt.Errorf("primary assignment overlaps existing assignment")
		}
	}

	var id int
	err = tx.QueryRow(ctx, `
		INSERT INTO hr.assignments (company_id, worker_id, department_id, job_id, manager_id, location_id,
		    employment_type, start_date, end_date, is_primary)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date,NULLIF($9,'')::date,$10)
		RETURNING id`,
		companyID, workerID, req.DepartmentID, req.JobID, req.ManagerID, req.LocationID,
		empType, req.StartDate, req.EndDate, isPrimary).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("failed to create assignment: %w", err)
	}

	activated := false
	if isPrimary && worker.Status == "pre_hire" {
		if _, err := tx.Exec(ctx, `UPDATE hr.workers SET status='active', updated_at=NOW() WHERE id=$1 AND company_id=$2`, workerID, companyID); err != nil {
			return nil, err
		}
		activated = true
	}

	payload := map[string]any{
		"worker_id": workerID, "assignment_id": id, "start_date": req.StartDate,
		"is_primary": isPrimary, "company_id": companyID,
	}
	if err := r.writeOutbox(ctx, tx, "assignment.changed", "assignment", int64(id), payload); err != nil {
		return nil, err
	}
	if activated {
		payload["assignment_id"] = id
		if err := r.writeOutbox(ctx, tx, "worker.activated", "worker", int64(workerID), payload); err != nil {
			return nil, err
		}
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.assignments", int64(id), "create", nil, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return scanAssignment(r.db.QueryRow(ctx, assignmentSelect+` WHERE a.id=$1 AND a.company_id=$2`, id, companyID))
}
