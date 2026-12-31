package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/tenant"
)

type TimesheetFilter struct {
	WorkerID int
	Status   string
	From     string
	To       string
	Page     int
	PerPage  int
}

type TimeEventFilter struct {
	WorkerID int
	From     string
	To       string
	Page     int
	PerPage  int
}

func (r *HRRepo) companyLocation(ctx context.Context, companyID int) *time.Location {
	var tz string
	if err := r.db.QueryRow(ctx, `SELECT timezone FROM erp.companies WHERE id = $1`, companyID).Scan(&tz); err != nil || strings.TrimSpace(tz) == "" {
		tz = "Asia/Jakarta"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	return loc
}

// Clock mencatat raw_time_event (append-only) lalu menghitung ulang timesheet
// untuk hari kerja menurut timezone company.
func (r *HRRepo) Clock(ctx context.Context, userID int, eventType, note string) (*model.ClockResult, error) {
	if eventType != "clock_in" && eventType != "clock_out" {
		return nil, errors.New("invalid event type")
	}
	companyID := tenant.CompanyID(ctx)
	loc := r.companyLocation(ctx, companyID)

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	worker, err := scanWorker(tx.QueryRow(ctx, workerSelect+`
		WHERE w.company_id = $2 AND w.user_id = $1 AND w.status = 'active'
		ORDER BY w.id LIMIT 1`, userID, companyID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("no active employee record for current user")
		}
		return nil, err
	}

	now := time.Now().In(loc)
	var eventID int
	var eventTime time.Time
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr.raw_time_events (company_id, worker_id, event_type, event_time, source, note)
		VALUES ($1, $2, $3, $4, 'web', $5)
		RETURNING id, event_time`,
		companyID, worker.ID, eventType, now, note).Scan(&eventID, &eventTime); err != nil {
		return nil, fmt.Errorf("failed to record time event: %w", err)
	}

	ts, err := r.recalculateTimesheetTx(ctx, tx, companyID, worker.ID, now, loc)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	ts, err = r.GetTimesheet(ctx, ts.ID)
	if err != nil {
		return nil, err
	}
	event := model.RawTimeEvent{
		ID: eventID, WorkerID: worker.ID, WorkerNo: worker.WorkerNo, WorkerName: worker.FullName,
		EventType: eventType, EventTime: eventTime, Source: "web", Note: note, CreatedAt: eventTime,
	}
	msg := "Absensi berhasil dicatat"
	if ts.Status == "finalized" {
		msg = "Absensi tercatat, tetapi timesheet hari ini sudah difinalisasi"
	}
	return &model.ClockResult{Event: event, Timesheet: ts, Message: msg}, nil
}

func (r *HRRepo) recalculateTimesheetTx(ctx context.Context, tx pgx.Tx, companyID, workerID int, at time.Time, loc *time.Location) (*model.Timesheet, error) {
	local := at.In(loc)
	workDate := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	dayStart := workDate.UTC()
	dayEnd := workDate.Add(24 * time.Hour).UTC()

	// Jika sudah finalized, jangan diubah; koreksi dilakukan via adjustment.
	var existingID int
	var existingStatus string
	err := tx.QueryRow(ctx, `
		SELECT id, status FROM hr.timesheets
		WHERE company_id = $1 AND worker_id = $2 AND work_date = $3::date
		FOR UPDATE`, companyID, workerID, workDate.Format("2006-01-02")).Scan(&existingID, &existingStatus)
	if err == nil && existingStatus == "finalized" {
		var ts model.Timesheet
		err = tx.QueryRow(ctx, timesheetSelect+` WHERE t.id = $1 AND t.company_id = $2`, existingID, companyID).Scan(
			&ts.ID, &ts.WorkerID, &ts.WorkerNo, &ts.WorkerName, &ts.WorkDate,
			&ts.ClockIn, &ts.ClockOut, &ts.WorkedMinutes, &ts.LateMinutes, &ts.OvertimeMinutes,
			&ts.Status, &ts.FinalizedAt, &ts.CreatedAt, &ts.UpdatedAt)
		if err != nil {
			return nil, err
		}
		return &ts, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT event_type, event_time FROM hr.raw_time_events
		WHERE company_id = $1 AND worker_id = $2 AND event_time >= $3 AND event_time < $4
		ORDER BY event_time, id`, companyID, workerID, dayStart, dayEnd)
	if err != nil {
		return nil, err
	}
	var clockIn, clockOut *time.Time
	for rows.Next() {
		var et string
		var t time.Time
		if err := rows.Scan(&et, &t); err != nil {
			rows.Close()
			return nil, err
		}
		if et == "clock_in" {
			if clockIn == nil || t.Before(*clockIn) {
				tt := t
				clockIn = &tt
			}
		} else if et == "clock_out" {
			if clockOut == nil || t.After(*clockOut) {
				tt := t
				clockOut = &tt
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if clockIn == nil {
		return nil, errors.New("no clock-in event found for the day")
	}
	if clockOut != nil && clockOut.Before(*clockIn) {
		clockOut = nil
	}

	// Ambil shift dari schedule hari itu; fallback ke shift aktif pertama
	// atau default 08:00-17:00 dengan istirahat 60 menit.
	startStr, endStr, breakMin, crossMidnight := "08:00", "17:00", 60, false
	var sStart, sEnd string
	var sBreak int
	var sCross bool
	err = tx.QueryRow(ctx, `
		SELECT to_char(s.start_time,'HH24:MI'), to_char(s.end_time,'HH24:MI'), s.break_minutes, s.cross_midnight
		FROM hr.schedules sc
		JOIN hr.shifts s ON s.id = sc.shift_id AND s.company_id = sc.company_id
		WHERE sc.company_id = $1 AND sc.worker_id = $2 AND sc.work_date = $3::date
		  AND sc.is_day_off = FALSE
		LIMIT 1`, companyID, workerID, workDate.Format("2006-01-02")).Scan(&sStart, &sEnd, &sBreak, &sCross)
	if err != nil {
		err = tx.QueryRow(ctx, `
			SELECT to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI'), break_minutes, cross_midnight
			FROM hr.shifts WHERE company_id = $1 AND is_active = TRUE ORDER BY id LIMIT 1`, companyID).Scan(&sStart, &sEnd, &sBreak, &sCross)
	}
	if err == nil {
		startStr, endStr, breakMin, crossMidnight = sStart, sEnd, sBreak, sCross
	}

	shiftStart := parseLocalTime(workDate, startStr, loc)
	shiftEnd := parseLocalTime(workDate, endStr, loc)
	if crossMidnight || !shiftEnd.After(shiftStart) {
		shiftEnd = shiftEnd.Add(24 * time.Hour)
	}
	expectedMinutes := int(math.Round(shiftEnd.Sub(shiftStart).Minutes())) - breakMin
	if expectedMinutes < 0 {
		expectedMinutes = 0
	}

	lateMinutes := 0
	if ci := clockIn.In(loc); ci.After(shiftStart) {
		lateMinutes = int(math.Round(ci.Sub(shiftStart).Minutes()))
	}
	workedMinutes := 0
	overtimeMinutes := 0
	if clockOut != nil {
		diff := int(math.Round(clockOut.Sub(*clockIn).Minutes()))
		if diff > breakMin {
			diff -= breakMin
		}
		if diff < 0 {
			diff = 0
		}
		workedMinutes = diff
		if workedMinutes > expectedMinutes {
			overtimeMinutes = workedMinutes - expectedMinutes
		}
	}

	var tsID int
	if existingID > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE hr.timesheets
			SET clock_in = $1, clock_out = $2, worked_minutes = $3, late_minutes = $4,
			    overtime_minutes = $5, updated_at = NOW()
			WHERE id = $6 AND company_id = $7 AND status = 'draft'`,
			clockIn, clockOut, workedMinutes, lateMinutes, overtimeMinutes, existingID, companyID); err != nil {
			return nil, err
		}
		tsID = existingID
	} else {
		if err := tx.QueryRow(ctx, `
			INSERT INTO hr.timesheets (company_id, worker_id, work_date, clock_in, clock_out,
			    worked_minutes, late_minutes, overtime_minutes, status)
			VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8,'draft') RETURNING id`,
			companyID, workerID, workDate.Format("2006-01-02"), clockIn, clockOut,
			workedMinutes, lateMinutes, overtimeMinutes).Scan(&tsID); err != nil {
			return nil, fmt.Errorf("failed to save timesheet: %w", err)
		}
	}
	var ts model.Timesheet
	if err := tx.QueryRow(ctx, timesheetSelect+` WHERE t.id = $1 AND t.company_id = $2`, tsID, companyID).Scan(
		&ts.ID, &ts.WorkerID, &ts.WorkerNo, &ts.WorkerName, &ts.WorkDate,
		&ts.ClockIn, &ts.ClockOut, &ts.WorkedMinutes, &ts.LateMinutes, &ts.OvertimeMinutes,
		&ts.Status, &ts.FinalizedAt, &ts.CreatedAt, &ts.UpdatedAt); err != nil {
		return nil, err
	}
	return &ts, nil
}

func parseLocalTime(day time.Time, hhmm string, loc *time.Location) time.Time {
	parts := strings.SplitN(strings.TrimSpace(hhmm), ":", 2)
	hh, mm := 0, 0
	if len(parts) >= 1 {
		fmt.Sscanf(parts[0], "%d", &hh)
	}
	if len(parts) >= 2 {
		fmt.Sscanf(parts[1], "%d", &mm)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), hh, mm, 0, 0, loc)
}

const timesheetSelect = `
	SELECT t.id, t.worker_id, w.worker_no, w.full_name, to_char(t.work_date,'YYYY-MM-DD'),
	       t.clock_in, t.clock_out, t.worked_minutes, t.late_minutes, t.overtime_minutes,
	       t.status, t.finalized_at, t.created_at, t.updated_at
	FROM hr.timesheets t
	JOIN hr.workers w ON w.id = t.worker_id AND w.company_id = t.company_id`

func scanTimesheet(row pgx.Row) (*model.Timesheet, error) {
	var t model.Timesheet
	if err := row.Scan(&t.ID, &t.WorkerID, &t.WorkerNo, &t.WorkerName, &t.WorkDate,
		&t.ClockIn, &t.ClockOut, &t.WorkedMinutes, &t.LateMinutes, &t.OvertimeMinutes,
		&t.Status, &t.FinalizedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *HRRepo) GetTimesheet(ctx context.Context, id int) (*model.Timesheet, error) {
	companyID := tenant.CompanyID(ctx)
	return scanTimesheet(r.db.QueryRow(ctx, timesheetSelect+` WHERE t.id = $1 AND t.company_id = $2`, id, companyID))
}

func (r *HRRepo) GetTimesheetByWorkerDate(ctx context.Context, workerID int, workDate string) (*model.Timesheet, error) {
	companyID := tenant.CompanyID(ctx)
	return scanTimesheet(r.db.QueryRow(ctx, timesheetSelect+`
		WHERE t.company_id = $1 AND t.worker_id = $2 AND t.work_date = $3::date`, companyID, workerID, workDate))
}

func (r *HRRepo) ListTimesheets(ctx context.Context, f TimesheetFilter) ([]model.Timesheet, int, error) {
	companyID := tenant.CompanyID(ctx)
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage <= 0 {
		f.PerPage = 20
	}
	where := ` WHERE t.company_id = $1
		AND ($2 = 0 OR t.worker_id = $2)
		AND ($3 = '' OR t.status = $3)
		AND ($4 = '' OR t.work_date >= NULLIF($4,'')::date)
		AND ($5 = '' OR t.work_date <= NULLIF($5,'')::date)`
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.timesheets t`+where,
		companyID, f.WorkerID, f.Status, f.From, f.To).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, timesheetSelect+where+`
		ORDER BY t.work_date DESC, t.id DESC LIMIT $6 OFFSET $7`,
		companyID, f.WorkerID, f.Status, f.From, f.To, f.PerPage, (f.Page-1)*f.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.Timesheet, 0)
	for rows.Next() {
		t, err := scanTimesheet(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *t)
	}
	return out, total, rows.Err()
}

func (r *HRRepo) FinalizeTimesheet(ctx context.Context, id, actorUserID int) (*model.Timesheet, error) {
	companyID := tenant.CompanyID(ctx)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var workerID int
	var workDate string
	var worked, late, overtime int
	var status string
	if err := tx.QueryRow(ctx, `
		SELECT worker_id, to_char(work_date,'YYYY-MM-DD'), worked_minutes, late_minutes, overtime_minutes, status
		FROM hr.timesheets WHERE id = $1 AND company_id = $2 FOR UPDATE`, id, companyID).Scan(
		&workerID, &workDate, &worked, &late, &overtime, &status); err != nil {
		return nil, err
	}
	if status == "finalized" {
		return nil, errors.New("timesheet already finalized")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE hr.timesheets SET status = 'finalized', finalized_at = NOW(), finalized_by = $1, updated_at = NOW()
		WHERE id = $2 AND company_id = $3`, actorUserID, id, companyID); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"worker_id": workerID, "work_date": workDate, "worked_minutes": worked,
		"late_minutes": late, "overtime_minutes": overtime, "company_id": companyID, "tenant_id": companyID,
	}
	if err := r.writeOutbox(ctx, tx, "attendance.timesheet.finalized", "timesheet", int64(id), payload); err != nil {
		return nil, err
	}
	if err := r.writeAudit(ctx, tx, actorUserID, "hr.timesheets", int64(id), "finalize",
		map[string]string{"status": status}, map[string]string{"status": "finalized"}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetTimesheet(ctx, id)
}

func (r *HRRepo) ListTimeEvents(ctx context.Context, f TimeEventFilter) ([]model.RawTimeEvent, int, error) {
	companyID := tenant.CompanyID(ctx)
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage <= 0 {
		f.PerPage = 20
	}
	where := ` WHERE e.company_id = $1
		AND ($2 = 0 OR e.worker_id = $2)
		AND ($3 = '' OR (e.event_time AT TIME ZONE 'Asia/Jakarta')::date >= NULLIF($3,'')::date)
		AND ($4 = '' OR (e.event_time AT TIME ZONE 'Asia/Jakarta')::date <= NULLIF($4,'')::date)`
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM hr.raw_time_events e`+where,
		companyID, f.WorkerID, f.From, f.To).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, `
		SELECT e.id, e.worker_id, w.worker_no, w.full_name, e.event_type, e.event_time,
		       e.source, COALESCE(e.note,''), e.created_at
		FROM hr.raw_time_events e
		JOIN hr.workers w ON w.id = e.worker_id AND w.company_id = e.company_id`+where+`
		ORDER BY e.event_time DESC, e.id DESC LIMIT $5 OFFSET $6`,
		companyID, f.WorkerID, f.From, f.To, f.PerPage, (f.Page-1)*f.PerPage)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]model.RawTimeEvent, 0)
	for rows.Next() {
		var e model.RawTimeEvent
		if err := rows.Scan(&e.ID, &e.WorkerID, &e.WorkerNo, &e.WorkerName, &e.EventType, &e.EventTime,
			&e.Source, &e.Note, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}
