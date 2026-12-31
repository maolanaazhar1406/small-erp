package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/repository"
)

// ---------- ADMIN / HR ATTENDANCE ----------

func (h *HRHandler) ListTimesheets(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := r.URL.Query()
	workerID, _ := strconv.Atoi(q.Get("worker_id"))
	items, total, err := h.repo.ListTimesheets(r.Context(), repository.TimesheetFilter{
		WorkerID: workerID, Status: strings.TrimSpace(q.Get("status")),
		From: q.Get("from"), To: q.Get("to"), Page: page, PerPage: perPage,
	})
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list timesheets")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Timesheets retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) GetTimesheet(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetTimesheet(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Timesheet not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Timesheet retrieved", item)
}

func (h *HRHandler) FinalizeTimesheet(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.FinalizeTimesheet(r.Context(), id, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Timesheet not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Timesheet finalized", item)
}

func (h *HRHandler) ListTimeEvents(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := r.URL.Query()
	workerID, _ := strconv.Atoi(q.Get("worker_id"))
	items, total, err := h.repo.ListTimeEvents(r.Context(), repository.TimeEventFilter{
		WorkerID: workerID, From: q.Get("from"), To: q.Get("to"), Page: page, PerPage: perPage,
	})
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list time events")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Time events retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

// ---------- SELF SERVICE (WEB ATTENDANCE FOR ANY ROLE) ----------

func (h *HRHandler) ClockIn(w http.ResponseWriter, r *http.Request) {
	h.clock(w, r, "clock_in")
}

func (h *HRHandler) ClockOut(w http.ResponseWriter, r *http.Request) {
	h.clock(w, r, "clock_out")
}

func (h *HRHandler) clock(w http.ResponseWriter, r *http.Request, eventType string) {
	var req model.ClockRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	userID := middleware.GetUserIDFromContext(r.Context())
	result, err := h.repo.Clock(r.Context(), userID, eventType, req.Note)
	if err != nil {
		respondRepoError(w, err, "Failed to record attendance")
		return
	}
	msg := "Absensi berhasil dicatat"
	if result.Message != "" {
		msg = result.Message
	}
	model.RespondSuccess(w, http.StatusOK, msg, result)
}

func (h *HRHandler) MyTimesheets(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	worker, err := h.repo.EnsureWorkerForUser(r.Context(), userID)
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	page, perPage := model.GetPaginationParams(r)
	q := r.URL.Query()
	items, total, err := h.repo.ListTimesheets(r.Context(), repository.TimesheetFilter{
		WorkerID: worker.ID, From: q.Get("from"), To: q.Get("to"), Page: page, PerPage: perPage,
	})
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list timesheets")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Timesheets retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) MyToday(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	worker, err := h.repo.EnsureWorkerForUser(r.Context(), userID)
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	ts, err := h.repo.TodayTimesheet(r.Context(), worker.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			model.RespondSuccess(w, http.StatusOK, "No timesheet for today", nil)
			return
		}
		model.RespondError(w, http.StatusInternalServerError, "Failed to load today's timesheet")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Today's timesheet retrieved", ts)
}
