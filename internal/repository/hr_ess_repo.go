package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/tenant"
)

// EnsureWorkerForUser memastikan setiap user (semua role ERP) memiliki worker
// di company aktif sehingga fitur ESS dapat dipakai tanpa provisioning manual.
func (r *HRRepo) EnsureWorkerForUser(ctx context.Context, userID int) (*model.Worker, error) {
	companyID := tenant.CompanyID(ctx)
	// Cek worker yang sudah ada (termasuk status non-active agar unique user_id terjaga).
	var existingID int
	var status string
	err := r.db.QueryRow(ctx, `SELECT id, status FROM hr.workers WHERE company_id=$1 AND user_id=$2`, companyID, userID).Scan(&existingID, &status)
	if err == nil {
		if status == "terminated" || status == "inactive" {
			return nil, errors.New("employee record is not active")
		}
		return r.GetWorker(ctx, existingID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `SELECT id, status FROM hr.workers WHERE company_id=$1 AND user_id=$2 FOR UPDATE`, companyID, userID).Scan(&existingID, &status)
	if err == nil {
		if status == "terminated" || status == "inactive" {
			return nil, errors.New("employee record is not active")
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return r.GetWorker(ctx, existingID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	var username, email, fullName string
	if err := tx.QueryRow(ctx, `SELECT username, email, full_name FROM erp.users WHERE id=$1`, userID).Scan(&username, &email, &fullName); err != nil {
		return nil, err
	}

	workerNo := fmt.Sprintf("EMP-%04d", userID)
	var noCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM hr.workers WHERE company_id=$1 AND worker_no=$2`, companyID, workerNo).Scan(&noCount); err != nil {
		return nil, err
	}
	if noCount > 0 {
		workerNo = fmt.Sprintf("EMP-U%04d", userID)
	}

	var workerID int
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.workers (company_id, user_id, worker_no, full_name, contact, join_date, status, tax_status)
		VALUES ($1,$2,$3,$4,$5,CURRENT_DATE,'active','TK/0') RETURNING id`,
		companyID, userID, workerNo, fullName, email).Scan(&workerID); err != nil {
		return nil, fmt.Errorf("failed to provision employee record: %w", err)
	}

	var deptID, jobID, locID, compID *int
	_ = tx.QueryRow(ctx, `SELECT id FROM hr.departments WHERE company_id=$1 ORDER BY id LIMIT 1`, companyID).Scan(&deptID)
	_ = tx.QueryRow(ctx, `SELECT id FROM hr.jobs WHERE company_id=$1 ORDER BY id LIMIT 1`, companyID).Scan(&jobID)
	_ = tx.QueryRow(ctx, `SELECT id FROM hr.locations WHERE company_id=$1 ORDER BY id LIMIT 1`, companyID).Scan(&locID)
	_ = tx.QueryRow(ctx, `SELECT id FROM hr.pay_components WHERE company_id=$1 AND code='BASIC' LIMIT 1`, companyID).Scan(&compID)

	if _, err := tx.Exec(ctx, `
		INSERT INTO hr.assignments (company_id, worker_id, department_id, job_id, location_id, employment_type, start_date, is_primary)
		VALUES ($1,$2,$3,$4,$5,'permanent',CURRENT_DATE,TRUE)`,
		companyID, workerID, deptID, jobID, locID); err != nil {
		return nil, err
	}
	if compID != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO hr.employee_compensations (company_id, worker_id, component_id, amount, effective_from)
			VALUES ($1,$2,$3,5000000,CURRENT_DATE)`, companyID, workerID, *compID); err != nil {
			return nil, err
		}
	}
	if err := r.ensureAnnualAccrualTx(ctx, tx, companyID, workerID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetWorker(ctx, workerID)
}

func (r *HRRepo) GetESSProfile(ctx context.Context, userID int) (*model.ESSProfile, error) {
	companyID := tenant.CompanyID(ctx)
	worker, err := r.EnsureWorkerForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	profile := &model.ESSProfile{Worker: *worker}
	if asn, err := r.GetActiveAssignment(ctx, worker.ID); err == nil {
		profile.Assignment = asn
		profile.Onboarding = asn.EmploymentType
	}
	var email, username string
	if err := r.db.QueryRow(ctx, `SELECT email, username FROM erp.users WHERE id=$1`, userID).Scan(&email, &username); err == nil {
		profile.Email = email
		profile.Username = username
	}
	var ca model.CompanyAccess
	if err := r.db.QueryRow(ctx, `
		SELECT c.id, c.code, c.name, uc.role_id, r.name, uc.is_default
		FROM erp.user_companies uc
		JOIN erp.companies c ON c.id = uc.company_id
		JOIN erp.roles r ON r.id = uc.role_id
		WHERE uc.user_id=$1 AND uc.company_id=$2`, userID, companyID).Scan(
		&ca.ID, &ca.Code, &ca.Name, &ca.RoleID, &ca.RoleName, &ca.IsDefault); err == nil {
		profile.Company = ca
	}
	return profile, nil
}

func (r *HRRepo) UpdateESSProfile(ctx context.Context, userID int, req model.ESSProfileUpdateRequest) (*model.ESSProfile, error) {
	companyID := tenant.CompanyID(ctx)
	worker, err := r.EnsureWorkerForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := r.db.Exec(ctx, `
		UPDATE hr.workers SET contact=$1, address=$2, bank_name=$3, bank_account=$4,
		       bank_account_name=$5, updated_at=NOW()
		WHERE id=$6 AND company_id=$7`,
		req.Contact, req.Address, req.BankName, req.BankAccount, req.BankAccountName, worker.ID, companyID); err != nil {
		return nil, err
	}
	return r.GetESSProfile(ctx, userID)
}

func (r *HRRepo) TodayTimesheet(ctx context.Context, workerID int) (*model.Timesheet, error) {
	loc := r.companyLocation(ctx, tenant.CompanyID(ctx))
	workDate := time.Now().In(loc).Format("2006-01-02")
	return r.GetTimesheetByWorkerDate(ctx, workerID, workDate)
}

// ---------- Notifications ----------

func (r *HRRepo) ListNotifications(ctx context.Context, userID int, unreadOnly bool, page, perPage int) ([]model.Notification, int, error) {
	companyID := tenant.CompanyID(ctx)
	if page < 1 {
		page = 1
	}
	if perPage <= 0 {
		perPage = 20
	}
	where := ` WHERE company_id=$1 AND user_id=$2 AND ($3 = FALSE OR is_read = FALSE)`
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.notifications`+where, companyID, userID, unreadOnly).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, title, message, notification_type, COALESCE(link,''), is_read, created_at
		FROM hr.notifications`+where+`
		ORDER BY created_at DESC, id DESC LIMIT $4 OFFSET $5`,
		companyID, userID, unreadOnly, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Notification, 0)
	for rows.Next() {
		var n model.Notification
		if err := rows.Scan(&n.ID, &n.Title, &n.Message, &n.NotificationType, &n.Link, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, n)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) UnreadNotificationCount(ctx context.Context, userID int) (int, error) {
	companyID := tenant.CompanyID(ctx)
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.notifications WHERE company_id=$1 AND user_id=$2 AND is_read=FALSE`, companyID, userID).Scan(&count)
	return count, err
}

func (r *HRRepo) MarkNotificationRead(ctx context.Context, id, userID int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `UPDATE hr.notifications SET is_read=TRUE WHERE id=$1 AND company_id=$2 AND user_id=$3`, id, companyID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *HRRepo) MarkAllNotificationsRead(ctx context.Context, userID int) error {
	companyID := tenant.CompanyID(ctx)
	_, err := r.db.Exec(ctx, `UPDATE hr.notifications SET is_read=TRUE WHERE company_id=$1 AND user_id=$2 AND is_read=FALSE`, companyID, userID)
	return err
}

// ---------- Outbox ----------

func (r *HRRepo) ListOutboxEvents(ctx context.Context, status string, limit int) ([]map[string]any, error) {
	companyID := tenant.CompanyID(ctx)
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `
		SELECT event_id::text, event_type, aggregate_type, COALESCE(aggregate_id,0),
		       schema_version, status, occurred_at, payload
		FROM hr.outbox_events
		WHERE company_id=$1 AND ($2='' OR status=$2)
		ORDER BY id DESC LIMIT $3`, companyID, strings.TrimSpace(status), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var eventID, eventType, aggType, evStatus string
		var aggID int64
		var version int
		var occurredAt time.Time
		var payload []byte
		if err := rows.Scan(&eventID, &eventType, &aggType, &aggID, &version, &evStatus, &occurredAt, &payload); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"event_id": eventID, "event_type": eventType, "aggregate_type": aggType,
			"aggregate_id": aggID, "schema_version": version, "status": evStatus,
			"occurred_at": occurredAt, "payload": string(payload),
		})
	}
	return out, rows.Err()
}
