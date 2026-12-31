package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/tenant"
)

type LeaveRequestFilter struct {
	WorkerID int
	Status   string
	Page     int
	PerPage  int
}

func (r *HRRepo) ListLeaveTypes(ctx context.Context) ([]model.LeaveType, error) {
	companyID := tenant.CompanyID(ctx)
	rows, err := r.db.Query(ctx, `
		SELECT lt.id, lt.code, lt.name, lt.is_paid, lt.requires_attachment, lt.is_active,
		       COALESCE(p.accrual_amount, 0)::float8, lt.created_at, lt.updated_at
		FROM hr.leave_types lt
		LEFT JOIN LATERAL (
			SELECT accrual_amount FROM hr.leave_plans
			WHERE leave_type_id = lt.id AND company_id = lt.company_id
			  AND effective_from <= CURRENT_DATE AND (effective_to IS NULL OR effective_to >= CURRENT_DATE)
			ORDER BY effective_from DESC LIMIT 1
		) p ON TRUE
		WHERE lt.company_id = $1
		ORDER BY lt.id`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.LeaveType, 0)
	for rows.Next() {
		var t model.LeaveType
		if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.IsPaid, &t.RequiresAttachment, &t.IsActive,
			&t.AccrualAmount, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *HRRepo) GetLeaveType(ctx context.Context, id int) (*model.LeaveType, error) {
	companyID := tenant.CompanyID(ctx)
	var t model.LeaveType
	err := r.db.QueryRow(ctx, `
		SELECT lt.id, lt.code, lt.name, lt.is_paid, lt.requires_attachment, lt.is_active,
		       COALESCE(p.accrual_amount, 0)::float8, lt.created_at, lt.updated_at
		FROM hr.leave_types lt
		LEFT JOIN LATERAL (
			SELECT accrual_amount FROM hr.leave_plans
			WHERE leave_type_id = lt.id AND company_id = lt.company_id
			  AND effective_from <= CURRENT_DATE AND (effective_to IS NULL OR effective_to >= CURRENT_DATE)
			ORDER BY effective_from DESC LIMIT 1
		) p ON TRUE
		WHERE lt.id = $1 AND lt.company_id = $2`, id, companyID).Scan(
		&t.ID, &t.Code, &t.Name, &t.IsPaid, &t.RequiresAttachment, &t.IsActive,
		&t.AccrualAmount, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *HRRepo) CreateLeaveType(ctx context.Context, req model.LeaveTypeRequest, actorUserID int) (*model.LeaveType, error) {
	companyID := tenant.CompanyID(ctx)
	isPaid := true
	if req.IsPaid != nil {
		isPaid = *req.IsPaid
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
		INSERT INTO hr.leave_types (company_id, code, name, is_paid, requires_attachment, is_active)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		companyID, req.Code, req.Name, isPaid, req.RequiresAttachment, isActive).Scan(&id); err != nil {
		return nil, fmt.Errorf("failed to create leave type: %w", err)
	}
	if req.AccrualAmount > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO hr.leave_plans (company_id, leave_type_id, effective_from, accrual_amount, accrual_period)
			VALUES ($1,$2,date_trunc('year', CURRENT_DATE)::date,$3,'yearly')`,
			companyID, id, req.AccrualAmount); err != nil {
			return nil, err
		}
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.leave_types", int64(id), "create", nil, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetLeaveType(ctx, id)
}

func (r *HRRepo) UpdateLeaveType(ctx context.Context, id int, req model.LeaveTypeRequest, actorUserID int) (*model.LeaveType, error) {
	companyID := tenant.CompanyID(ctx)
	existing, err := r.GetLeaveType(ctx, id)
	if err != nil {
		return nil, err
	}
	isPaid := existing.IsPaid
	if req.IsPaid != nil {
		isPaid = *req.IsPaid
	}
	isActive := existing.IsActive
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE hr.leave_types SET code=$1, name=$2, is_paid=$3, requires_attachment=$4, is_active=$5, updated_at=NOW()
		WHERE id=$6 AND company_id=$7`,
		req.Code, req.Name, isPaid, req.RequiresAttachment, isActive, id, companyID)
	if err != nil {
		return nil, fmt.Errorf("failed to update leave type: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}
	// Perbarui/ buat plan berjalan (tidak mengubah histori plan lama).
	var planID int
	err = tx.QueryRow(ctx, `
		SELECT id FROM hr.leave_plans
		WHERE company_id=$1 AND leave_type_id=$2
		  AND effective_from <= CURRENT_DATE AND (effective_to IS NULL OR effective_to >= CURRENT_DATE)
		ORDER BY effective_from DESC LIMIT 1 FOR UPDATE`, companyID, id).Scan(&planID)
	if err == nil {
		if _, err := tx.Exec(ctx, `UPDATE hr.leave_plans SET accrual_amount=$1 WHERE id=$2 AND company_id=$3`,
			req.AccrualAmount, planID, companyID); err != nil {
			return nil, err
		}
	} else if errors.Is(err, pgx.ErrNoRows) && req.AccrualAmount > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO hr.leave_plans (company_id, leave_type_id, effective_from, accrual_amount, accrual_period)
			VALUES ($1,$2,date_trunc('year', CURRENT_DATE)::date,$3,'yearly')`,
			companyID, id, req.AccrualAmount); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.leave_types", int64(id), "update", existing, req); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetLeaveType(ctx, id)
}

func (r *HRRepo) DeleteLeaveType(ctx context.Context, id int) error {
	companyID := tenant.CompanyID(ctx)
	tag, err := r.db.Exec(ctx, `DELETE FROM hr.leave_types WHERE id=$1 AND company_id=$2`, id, companyID)
	if err != nil {
		return fmt.Errorf("failed to delete leave type: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ensureAnnualAccrualTx menambahkan akrual tahun berjalan jika belum ada.
func (r *HRRepo) ensureAnnualAccrualTx(ctx context.Context, tx pgx.Tx, companyID, workerID int) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO hr.leave_balance_ledger
			(company_id, worker_id, leave_type_id, period_date, entry_type, days, note)
		SELECT $1, $2, p.leave_type_id, date_trunc('year', CURRENT_DATE)::date, 'accrual', p.accrual_amount, 'Yearly accrual'
		FROM (
			SELECT DISTINCT ON (lp.leave_type_id) lp.company_id, lp.leave_type_id, lp.accrual_amount
			FROM hr.leave_plans lp
			JOIN hr.leave_types lt ON lt.id = lp.leave_type_id AND lt.company_id = lp.company_id AND lt.is_active = TRUE
			WHERE lp.company_id = $1 AND lp.accrual_amount > 0
			  AND lp.effective_from <= CURRENT_DATE AND (lp.effective_to IS NULL OR lp.effective_to >= CURRENT_DATE)
			ORDER BY lp.leave_type_id, lp.effective_from DESC
		) p
		WHERE NOT EXISTS (
			SELECT 1 FROM hr.leave_balance_ledger l
			WHERE l.company_id = $1 AND l.worker_id = $2 AND l.leave_type_id = p.leave_type_id
			  AND l.entry_type = 'accrual' AND l.period_date = date_trunc('year', CURRENT_DATE)::date
		)`, companyID, workerID)
	return err
}

func (r *HRRepo) GetLeaveBalances(ctx context.Context, workerID int) ([]model.LeaveBalance, error) {
	companyID := tenant.CompanyID(ctx)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err := r.ensureAnnualAccrualTx(ctx, tx, companyID, workerID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT lt.id, lt.code, lt.name, lt.is_paid,
		       COALESCE(SUM(CASE WHEN l.entry_type = 'accrual' THEN l.days ELSE 0 END), 0)::float8,
		       COALESCE(SUM(CASE WHEN l.entry_type = 'taken' THEN ABS(l.days) ELSE 0 END), 0)::float8,
		       COALESCE(SUM(CASE WHEN l.entry_type = 'adjustment' THEN l.days ELSE 0 END), 0)::float8,
		       COALESCE(SUM(l.days), 0)::float8
		FROM hr.leave_types lt
		LEFT JOIN hr.leave_balance_ledger l
		  ON l.leave_type_id = lt.id AND l.worker_id = $2 AND l.company_id = lt.company_id
		WHERE lt.company_id = $1 AND lt.is_active = TRUE
		GROUP BY lt.id, lt.code, lt.name, lt.is_paid
		ORDER BY lt.id`, companyID, workerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.LeaveBalance, 0)
	for rows.Next() {
		var b model.LeaveBalance
		if err := rows.Scan(&b.LeaveTypeID, &b.Code, &b.Name, &b.IsPaid, &b.Accrued, &b.Taken, &b.Adjusted, &b.Balance); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *HRRepo) leaveBalanceFor(ctx context.Context, tx pgx.Tx, companyID, workerID, leaveTypeID int) (float64, error) {
	var bal float64
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(days), 0)::float8 FROM hr.leave_balance_ledger
		WHERE company_id=$1 AND worker_id=$2 AND leave_type_id=$3`,
		companyID, workerID, leaveTypeID).Scan(&bal)
	return bal, err
}

func countWeekdays(start, end time.Time) float64 {
	if end.Before(start) {
		return 0
	}
	days := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			days++
		}
	}
	return float64(days)
}

func (r *HRRepo) CreateLeaveRequest(ctx context.Context, actorUserID, workerID int, req model.CreateLeaveRequest) (*model.LeaveRequest, error) {
	companyID := tenant.CompanyID(ctx)
	start, err := time.Parse("2006-01-02", strings.TrimSpace(req.StartDate))
	if err != nil {
		return nil, errors.New("invalid start_date format (YYYY-MM-DD)")
	}
	end, err := time.Parse("2006-01-02", strings.TrimSpace(req.EndDate))
	if err != nil {
		return nil, errors.New("invalid end_date format (YYYY-MM-DD)")
	}
	if end.Before(start) {
		return nil, errors.New("end_date must be on or after start_date")
	}
	days := countWeekdays(start, end)
	if req.HalfDay {
		days = 0.5
	}
	if days <= 0 {
		return nil, errors.New("selected date range contains no working days")
	}
	if req.Days > 0 && !req.HalfDay {
		days = req.Days
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::bigint)`, workerID); err != nil {
		return nil, err
	}

	var ltCode, ltName string
	var isPaid, isActive bool
	if err := tx.QueryRow(ctx, `
		SELECT code, name, is_paid, is_active FROM hr.leave_types
		WHERE id=$1 AND company_id=$2`, req.LeaveTypeID, companyID).Scan(&ltCode, &ltName, &isPaid, &isActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("leave type not found")
		}
		return nil, err
	}
	if !isActive {
		return nil, errors.New("leave type is inactive")
	}

	var overlap int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM hr.leave_requests
		WHERE company_id=$1 AND worker_id=$2 AND status IN ('pending','approved')
		  AND start_date <= $4::date AND end_date >= $3::date`,
		companyID, workerID, req.StartDate, req.EndDate).Scan(&overlap); err != nil {
		return nil, err
	}
	if overlap > 0 {
		return nil, errors.New("leave request overlaps with an existing request")
	}

	if err := r.ensureAnnualAccrualTx(ctx, tx, companyID, workerID); err != nil {
		return nil, err
	}
	if isPaid {
		bal, err := r.leaveBalanceFor(ctx, tx, companyID, workerID, req.LeaveTypeID)
		if err != nil {
			return nil, err
		}
		if bal < days {
			return nil, fmt.Errorf("insufficient leave balance: available %.2f days, requested %.2f days", bal, days)
		}
	}

	var id int
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.leave_requests (company_id, worker_id, leave_type_id, start_date, end_date,
		    days, half_day, reason, status)
		VALUES ($1,$2,$3,$4::date,$5::date,$6,$7,$8,'pending') RETURNING id`,
		companyID, workerID, req.LeaveTypeID, req.StartDate, req.EndDate, days, req.HalfDay, req.Reason).Scan(&id); err != nil {
		return nil, fmt.Errorf("failed to create leave request: %w", err)
	}
	payload := map[string]any{
		"leave_request_id": id, "worker_id": workerID, "leave_type_id": req.LeaveTypeID,
		"leave_type_code": ltCode, "start_date": req.StartDate, "end_date": req.EndDate,
		"days": days, "is_paid": isPaid, "company_id": companyID, "tenant_id": companyID,
	}
	if err := r.writeOutbox(ctx, tx, "leave.requested", "leave_request", int64(id), payload); err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.leave_requests", int64(id), "create", nil, payload); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetLeaveRequest(ctx, id)
}

func (r *HRRepo) GetLeaveRequest(ctx context.Context, id int) (*model.LeaveRequest, error) {
	companyID := tenant.CompanyID(ctx)
	return scanLeaveRequest(r.db.QueryRow(ctx, leaveRequestSelect+` WHERE lr.id=$1 AND lr.company_id=$2`, id, companyID))
}

const leaveRequestSelect = `
	SELECT lr.id, lr.worker_id, w.worker_no, w.full_name, lr.leave_type_id, lt.code, lt.name,
	       to_char(lr.start_date,'YYYY-MM-DD'), to_char(lr.end_date,'YYYY-MM-DD'),
	       lr.days::float8, lr.half_day, COALESCE(lr.reason,''), lr.status,
	       lr.approved_by, COALESCE(u.full_name,''), lr.approved_at, COALESCE(lr.rejection_reason,''),
	       lr.created_at, lr.updated_at
	FROM hr.leave_requests lr
	JOIN hr.workers w ON w.id = lr.worker_id AND w.company_id = lr.company_id
	JOIN hr.leave_types lt ON lt.id = lr.leave_type_id AND lt.company_id = lr.company_id
	LEFT JOIN erp.users u ON u.id = lr.approved_by`

func scanLeaveRequest(row pgx.Row) (*model.LeaveRequest, error) {
	var l model.LeaveRequest
	if err := row.Scan(&l.ID, &l.WorkerID, &l.WorkerNo, &l.WorkerName, &l.LeaveTypeID, &l.LeaveTypeCode, &l.LeaveTypeName,
		&l.StartDate, &l.EndDate, &l.Days, &l.HalfDay, &l.Reason, &l.Status,
		&l.ApprovedBy, &l.ApprovedByName, &l.ApprovedAt, &l.RejectionReason,
		&l.CreatedAt, &l.UpdatedAt); err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *HRRepo) ListLeaveRequests(ctx context.Context, f LeaveRequestFilter) ([]model.LeaveRequest, int, error) {
	companyID := tenant.CompanyID(ctx)
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage <= 0 {
		f.PerPage = 20
	}
	where := ` WHERE lr.company_id = $1
		AND ($2 = 0 OR lr.worker_id = $2)
		AND ($3 = '' OR lr.status = $3)`
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.leave_requests lr`+where, companyID, f.WorkerID, f.Status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, leaveRequestSelect+where+`
		ORDER BY lr.created_at DESC, lr.id DESC LIMIT $4 OFFSET $5`,
		companyID, f.WorkerID, f.Status, f.PerPage, (f.Page-1)*f.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.LeaveRequest, 0)
	for rows.Next() {
		l, err := scanLeaveRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *l)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) DecideLeaveRequest(ctx context.Context, id, actorUserID int, approve bool, reason string) (*model.LeaveRequest, error) {
	companyID := tenant.CompanyID(ctx)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var workerID, leaveTypeID int
	var userID *int
	var startDate, endDate, status, ltCode, ltName string
	var days float64
	var isPaid bool
	if err := tx.QueryRow(ctx, `
		SELECT lr.worker_id, lr.leave_type_id, w.user_id,
		       to_char(lr.start_date,'YYYY-MM-DD'), to_char(lr.end_date,'YYYY-MM-DD'),
		       lr.days::float8, lr.status, lt.code, lt.name, lt.is_paid
		FROM hr.leave_requests lr
		JOIN hr.workers w ON w.id = lr.worker_id AND w.company_id = lr.company_id
		JOIN hr.leave_types lt ON lt.id = lr.leave_type_id AND lt.company_id = lr.company_id
		WHERE lr.id = $1 AND lr.company_id = $2 FOR UPDATE OF lr`, id, companyID).Scan(
		&workerID, &leaveTypeID, &userID, &startDate, &endDate, &days, &status, &ltCode, &ltName, &isPaid); err != nil {
		return nil, err
	}
	if status != "pending" {
		return nil, errors.New("leave request has already been processed")
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1::bigint)`, workerID); err != nil {
		return nil, err
	}

	if approve {
		if err := r.ensureAnnualAccrualTx(ctx, tx, companyID, workerID); err != nil {
			return nil, err
		}
		if isPaid {
			bal, err := r.leaveBalanceFor(ctx, tx, companyID, workerID, leaveTypeID)
			if err != nil {
				return nil, err
			}
			if bal < days {
				return nil, fmt.Errorf("insufficient leave balance: available %.2f days, requested %.2f days", bal, days)
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO hr.leave_balance_ledger
				(company_id, worker_id, leave_type_id, period_date, entry_type, days, reference_type, reference_id, note, created_by)
			VALUES ($1,$2,$3,$4::date,'taken',$5,'leave_request',$6,$7,$8)`,
			companyID, workerID, leaveTypeID, startDate, -days, id, "Leave request #"+strconv.Itoa(id), actorUserID); err != nil {
			return nil, fmt.Errorf("failed to append leave ledger: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE hr.leave_requests SET status='approved', approved_by=$1, approved_at=NOW(), rejection_reason=NULL, updated_at=NOW()
			WHERE id=$2 AND company_id=$3`, actorUserID, id, companyID); err != nil {
			return nil, err
		}
		if err := r.writeNotification(ctx, tx, userID, "Cuti disetujui",
			fmt.Sprintf("Pengajuan %s (%s s.d. %s, %.2f hari) telah disetujui.", ltName, startDate, endDate, days), "/ess/leave"); err != nil {
			return nil, err
		}
		period := startDate[:7]
		payload := map[string]any{
			"leave_request_id": id, "worker_id": workerID, "leave_type_id": leaveTypeID,
			"leave_type_code": ltCode, "days": days, "is_paid": isPaid,
			"start_date": startDate, "end_date": endDate, "period": period,
			"company_id": companyID, "tenant_id": companyID,
		}
		if err := r.writeOutbox(ctx, tx, "leave.approved", "leave_request", int64(id), payload); err != nil {
			return nil, err
		}
		if err := r.writeAudit(ctx, tx, actorUserID, "hr.leave_requests", int64(id), "approve",
			map[string]any{"status": "pending"}, map[string]any{"status": "approved", "days": days}); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE hr.leave_requests SET status='rejected', approved_by=$1, approved_at=NOW(), rejection_reason=$2, updated_at=NOW()
			WHERE id=$3 AND company_id=$4`, actorUserID, reason, id, companyID); err != nil {
			return nil, err
		}
		if err := r.writeNotification(ctx, tx, userID, "Cuti ditolak",
			fmt.Sprintf("Pengajuan %s (%s s.d. %s) ditolak. Alasan: %s", ltName, startDate, endDate, reason), "/ess/leave"); err != nil {
			return nil, err
		}
		if err := r.writeAudit(ctx, tx, actorUserID, "hr.leave_requests", int64(id), "reject",
			map[string]any{"status": "pending"}, map[string]any{"status": "rejected", "reason": reason}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetLeaveRequest(ctx, id)
}

func (r *HRRepo) CancelLeaveRequest(ctx context.Context, id, actorUserID, restrictWorkerID int) (*model.LeaveRequest, error) {
	companyID := tenant.CompanyID(ctx)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var workerID int
	var status string
	if err := tx.QueryRow(ctx, `SELECT worker_id, status FROM hr.leave_requests WHERE id=$1 AND company_id=$2 FOR UPDATE`, id, companyID).Scan(&workerID, &status); err != nil {
		return nil, err
	}
	if restrictWorkerID > 0 && workerID != restrictWorkerID {
		return nil, errors.New("leave request not found")
	}
	if status != "pending" {
		return nil, errors.New("only pending leave requests can be cancelled")
	}
	if _, err := tx.Exec(ctx, `UPDATE hr.leave_requests SET status='cancelled', updated_at=NOW() WHERE id=$1 AND company_id=$2`, id, companyID); err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.leave_requests", int64(id), "cancel",
		map[string]any{"status": status}, map[string]any{"status": "cancelled"}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetLeaveRequest(ctx, id)
}
