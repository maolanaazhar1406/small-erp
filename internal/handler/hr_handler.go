package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/repository"
)

type HRHandler struct {
	db   *pgxpool.Pool
	repo *repository.HRRepo
}

func NewHRHandler(db *pgxpool.Pool) *HRHandler {
	return &HRHandler{db: db, repo: repository.NewHRRepo(db)}
}

func parseURLID(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	id, err := strconv.Atoi(chi.URLParam(r, name))
	if err != nil || id <= 0 {
		model.RespondError(w, http.StatusBadRequest, "Invalid ID")
		return 0, false
	}
	return id, true
}

func actorID(r *http.Request) int {
	return middleware.GetUserIDFromContext(r.Context())
}

func hasPermission(r *http.Request, permission string) bool {
	perms, ok := r.Context().Value(middleware.PermissionsKey).([]string)
	if !ok {
		return false
	}
	for _, p := range perms {
		if p == permission {
			return true
		}
	}
	return false
}

// ---------- DEPARTMENTS ----------

func (h *HRHandler) ListDepartments(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := h.repo.ListDepartments(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list departments")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Departments retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) GetDepartment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetDepartment(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Department not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Department retrieved", item)
}

func (h *HRHandler) CreateDepartment(w http.ResponseWriter, r *http.Request) {
	var req model.DepartmentRequest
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
	item, err := h.repo.CreateDepartment(r.Context(), req)
	if err != nil {
		respondRepoError(w, err, "Department not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Department created", item)
}

func (h *HRHandler) UpdateDepartment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.DepartmentRequest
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
	item, err := h.repo.UpdateDepartment(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Department not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Department updated", item)
}

func (h *HRHandler) DeleteDepartment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeleteDepartment(r.Context(), id); err != nil {
		respondRepoError(w, err, "Department not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Department deleted", nil)
}

// ---------- JOBS ----------

func (h *HRHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := h.repo.ListJobs(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list jobs")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Jobs retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetJob(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Job not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Job retrieved", item)
}

func (h *HRHandler) CreateJob(w http.ResponseWriter, r *http.Request) {
	var req model.JobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Title == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "title", Message: "is required"}})
		return
	}
	item, err := h.repo.CreateJob(r.Context(), req)
	if err != nil {
		respondRepoError(w, err, "Job not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Job created", item)
}

func (h *HRHandler) UpdateJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.JobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Title == "" {
		item, err := h.repo.GetJob(r.Context(), id)
		if err != nil {
			respondRepoError(w, err, "Job not found")
			return
		}
		req.Title = item.Title
	}
	item, err := h.repo.UpdateJob(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Job not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Job updated", item)
}

func (h *HRHandler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeleteJob(r.Context(), id); err != nil {
		respondRepoError(w, err, "Job not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Job deleted", nil)
}

// ---------- LOCATIONS ----------

func (h *HRHandler) ListLocations(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListLocations(r.Context())
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list locations")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Locations retrieved", items)
}

func (h *HRHandler) GetLocation(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetLocation(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Location not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Location retrieved", item)
}

func (h *HRHandler) CreateLocation(w http.ResponseWriter, r *http.Request) {
	var req model.LocationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Name == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "name", Message: "is required"}})
		return
	}
	item, err := h.repo.CreateLocation(r.Context(), req)
	if err != nil {
		respondRepoError(w, err, "Location not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Location created", item)
}

func (h *HRHandler) UpdateLocation(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.LocationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	item, err := h.repo.UpdateLocation(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Location not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Location updated", item)
}

func (h *HRHandler) DeleteLocation(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeleteLocation(r.Context(), id); err != nil {
		respondRepoError(w, err, "Location not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Location deleted", nil)
}

// ---------- SHIFTS ----------

func (h *HRHandler) ListShifts(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := h.repo.ListShifts(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list shifts")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Shifts retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) GetShift(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetShift(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Shift not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Shift retrieved", item)
}

func (h *HRHandler) CreateShift(w http.ResponseWriter, r *http.Request) {
	var req model.ShiftRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Name == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "name", Message: "is required"}})
		return
	}
	item, err := h.repo.CreateShift(r.Context(), req)
	if err != nil {
		respondRepoError(w, err, "Shift not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Shift created", item)
}

func (h *HRHandler) UpdateShift(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.ShiftRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	item, err := h.repo.UpdateShift(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Shift not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Shift updated", item)
}

func (h *HRHandler) DeleteShift(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeleteShift(r.Context(), id); err != nil {
		respondRepoError(w, err, "Shift not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Shift deleted", nil)
}

// ---------- WORKERS ----------

func (h *HRHandler) ListWorkers(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := h.repo.ListWorkers(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list employees")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Employees retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) GetWorker(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetWorker(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Employee not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Employee retrieved", item)
}

func (h *HRHandler) CreateWorker(w http.ResponseWriter, r *http.Request) {
	var req model.WorkerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.WorkerNo == "" || req.FullName == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "worker_no", Message: "is required"}, {Field: "full_name", Message: "is required"},
		})
		return
	}
	item, err := h.repo.CreateWorker(r.Context(), req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Employee not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Employee created", item)
}

func (h *HRHandler) UpdateWorker(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.WorkerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	existing, err := h.repo.GetWorker(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Employee not found")
		return
	}
	if req.WorkerNo == "" {
		req.WorkerNo = existing.WorkerNo
	}
	if req.FullName == "" {
		req.FullName = existing.FullName
	}
	item, err := h.repo.UpdateWorker(r.Context(), id, req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Employee not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Employee updated", item)
}

func (h *HRHandler) DeleteWorker(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeleteWorker(r.Context(), id); err != nil {
		respondRepoError(w, err, "Employee not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Employee deleted", nil)
}

func (h *HRHandler) ListAssignments(w http.ResponseWriter, r *http.Request) {
	workerID, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.repo.ListAssignments(r.Context(), workerID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list assignments")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Assignments retrieved", items)
}

func (h *HRHandler) CreateAssignment(w http.ResponseWriter, r *http.Request) {
	workerID, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.CreateAssignmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.StartDate == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "start_date", Message: "is required"}})
		return
	}
	item, err := h.repo.CreateAssignment(r.Context(), workerID, req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Employee not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Assignment created", item)
}
