package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/repository"
)

// ---------- LEAVE TYPES ----------

func (h *HRHandler) ListLeaveTypes(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListLeaveTypes(r.Context())
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list leave types")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Leave types retrieved", items)
}

func (h *HRHandler) CreateLeaveType(w http.ResponseWriter, r *http.Request) {
	var req model.LeaveTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Code == "" || req.Name == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "code", Message: "is required"}, {Field: "name", Message: "is required"},
		})
		return
	}
	item, err := h.repo.CreateLeaveType(r.Context(), req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Leave type not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Leave type created", item)
}

func (h *HRHandler) UpdateLeaveType(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.LeaveTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Code == "" || req.Name == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "code", Message: "is required"}, {Field: "name", Message: "is required"},
		})
		return
	}
	item, err := h.repo.UpdateLeaveType(r.Context(), id, req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Leave type not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Leave type updated", item)
}

func (h *HRHandler) DeleteLeaveType(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeleteLeaveType(r.Context(), id); err != nil {
		respondRepoError(w, err, "Leave type not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Leave type deleted", nil)
}

// ---------- LEAVE REQUESTS (ADMIN / MANAGER) ----------

func (h *HRHandler) ListLeaveRequests(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := r.URL.Query()
	workerID, _ := strconv.Atoi(q.Get("worker_id"))
	items, total, err := h.repo.ListLeaveRequests(r.Context(), repository.LeaveRequestFilter{
		WorkerID: workerID, Status: strings.TrimSpace(q.Get("status")), Page: page, PerPage: perPage,
	})
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list leave requests")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Leave requests retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) decideLeave(w http.ResponseWriter, r *http.Request, approve bool) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.LeaveDecisionRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	item, err := h.repo.DecideLeaveRequest(r.Context(), id, actorID(r), approve, req.Reason)
	if err != nil {
		respondRepoError(w, err, "Leave request not found")
		return
	}
	msg := "Leave request rejected"
	if approve {
		msg = "Leave request approved"
	}
	model.RespondSuccess(w, http.StatusOK, msg, item)
}

func (h *HRHandler) ApproveLeaveRequest(w http.ResponseWriter, r *http.Request) {
	h.decideLeave(w, r, true)
}

func (h *HRHandler) RejectLeaveRequest(w http.ResponseWriter, r *http.Request) {
	h.decideLeave(w, r, false)
}

func (h *HRHandler) CancelLeaveRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	restrictWorkerID := 0
	if !hasPermission(r, "hr:leave:manage") && !hasPermission(r, "hr:leave:approve") {
		worker, err := h.repo.EnsureWorkerForUser(r.Context(), middleware.GetUserIDFromContext(r.Context()))
		if err != nil {
			model.RespondError(w, http.StatusBadRequest, err.Error())
			return
		}
		restrictWorkerID = worker.ID
	}
	item, err := h.repo.CancelLeaveRequest(r.Context(), id, actorID(r), restrictWorkerID)
	if err != nil {
		respondRepoError(w, err, "Leave request not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Leave request cancelled", item)
}

// ---------- LEAVE BALANCES ----------

func (h *HRHandler) LeaveBalances(w http.ResponseWriter, r *http.Request) {
	workerID, _ := strconv.Atoi(r.URL.Query().Get("worker_id"))
	if workerID <= 0 || (!hasPermission(r, "hr:leave:manage") && !hasPermission(r, "hr:leave:approve") && !hasPermission(r, "hr:employees:read")) {
		worker, err := h.repo.EnsureWorkerForUser(r.Context(), middleware.GetUserIDFromContext(r.Context()))
		if err != nil {
			model.RespondError(w, http.StatusBadRequest, err.Error())
			return
		}
		workerID = worker.ID
	}
	items, err := h.repo.GetLeaveBalances(r.Context(), workerID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load leave balances")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Leave balances retrieved", items)
}

// ---------- ESS LEAVE (ANY AUTHENTICATED USER) ----------

func (h *HRHandler) MyLeaveRequests(w http.ResponseWriter, r *http.Request) {
	worker, err := h.repo.EnsureWorkerForUser(r.Context(), middleware.GetUserIDFromContext(r.Context()))
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	page, perPage := model.GetPaginationParams(r)
	items, total, err := h.repo.ListLeaveRequests(r.Context(), repository.LeaveRequestFilter{
		WorkerID: worker.ID, Status: strings.TrimSpace(r.URL.Query().Get("status")), Page: page, PerPage: perPage,
	})
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list leave requests")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Leave requests retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) CreateLeaveRequest(w http.ResponseWriter, r *http.Request) {
	var req model.CreateLeaveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.LeaveTypeID <= 0 || req.StartDate == "" || req.EndDate == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "leave_type_id", Message: "is required"},
			{Field: "start_date", Message: "is required"},
			{Field: "end_date", Message: "is required"},
		})
		return
	}
	workerID := 0
	if req.WorkerID > 0 && (hasPermission(r, "hr:leave:manage") || hasPermission(r, "hr:employees:update")) {
		// Pastikan worker milik company; GetWorker akan memfilter company.
		worker, err := h.repo.GetWorker(r.Context(), req.WorkerID)
		if err != nil {
			respondRepoError(w, err, "Employee not found")
			return
		}
		workerID = worker.ID
	} else {
		worker, err := h.repo.EnsureWorkerForUser(r.Context(), middleware.GetUserIDFromContext(r.Context()))
		if err != nil {
			model.RespondError(w, http.StatusBadRequest, err.Error())
			return
		}
		workerID = worker.ID
	}
	item, err := h.repo.CreateLeaveRequest(r.Context(), actorID(r), workerID, req)
	if err != nil {
		respondRepoError(w, err, "Leave request not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Leave request created", item)
}

func (h *HRHandler) MyLeaveBalances(w http.ResponseWriter, r *http.Request) {
	worker, err := h.repo.EnsureWorkerForUser(r.Context(), middleware.GetUserIDFromContext(r.Context()))
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	items, err := h.repo.GetLeaveBalances(r.Context(), worker.ID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load leave balances")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Leave balances retrieved", items)
}
