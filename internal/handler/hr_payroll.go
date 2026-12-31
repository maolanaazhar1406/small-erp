package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
)

// ---------- PAY COMPONENTS ----------

func (h *HRHandler) ListPayComponents(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListPayComponents(r.Context())
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list pay components")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Pay components retrieved", items)
}

func (h *HRHandler) CreatePayComponent(w http.ResponseWriter, r *http.Request) {
	var req model.PayComponentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Code == "" || req.Name == "" || req.ComponentType == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "code", Message: "is required"}, {Field: "name", Message: "is required"},
			{Field: "component_type", Message: "is required"},
		})
		return
	}
	item, err := h.repo.CreatePayComponent(r.Context(), req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Pay component not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Pay component created", item)
}

func (h *HRHandler) UpdatePayComponent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	var req model.PayComponentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	item, err := h.repo.UpdatePayComponent(r.Context(), id, req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Pay component not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Pay component updated", item)
}

func (h *HRHandler) DeletePayComponent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeletePayComponent(r.Context(), id); err != nil {
		respondRepoError(w, err, "Pay component not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Pay component deleted", nil)
}

// ---------- COMPENSATIONS ----------

func (h *HRHandler) ListCompensations(w http.ResponseWriter, r *http.Request) {
	workerID, _ := strconv.Atoi(r.URL.Query().Get("worker_id"))
	items, err := h.repo.ListCompensations(r.Context(), workerID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list compensations")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Compensations retrieved", items)
}

func (h *HRHandler) CreateCompensation(w http.ResponseWriter, r *http.Request) {
	var req model.CompensationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.WorkerID <= 0 || req.ComponentID <= 0 {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "worker_id", Message: "is required"}, {Field: "component_id", Message: "is required"},
		})
		return
	}
	item, err := h.repo.CreateCompensation(r.Context(), req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Compensation not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Compensation created", item)
}

func (h *HRHandler) DeleteCompensation(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	if err := h.repo.DeleteCompensation(r.Context(), id); err != nil {
		respondRepoError(w, err, "Compensation not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Compensation deleted", nil)
}

// ---------- SETTINGS & TAX BRACKETS ----------

func (h *HRHandler) GetPayrollSettings(w http.ResponseWriter, r *http.Request) {
	item, err := h.repo.GetPayrollSettings(r.Context())
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load payroll settings")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payroll settings retrieved", item)
}

func (h *HRHandler) UpdatePayrollSettings(w http.ResponseWriter, r *http.Request) {
	var req model.PayrollSettings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	item, err := h.repo.UpdatePayrollSettings(r.Context(), req, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Payroll settings not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payroll settings updated", item)
}

func (h *HRHandler) GetIncomeTaxBrackets(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.GetIncomeTaxBrackets(r.Context())
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load income tax brackets")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Income tax brackets retrieved", items)
}

type replaceBracketsRequest struct {
	EffectiveFrom string                   `json:"effective_from"`
	Brackets      []model.IncomeTaxBracket `json:"brackets"`
}

func (h *HRHandler) ReplaceIncomeTaxBrackets(w http.ResponseWriter, r *http.Request) {
	var req replaceBracketsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	items, err := h.repo.ReplaceIncomeTaxBrackets(r.Context(), req.EffectiveFrom, req.Brackets, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Income tax brackets not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Income tax brackets updated", items)
}

// ---------- PAYROLL RUNS ----------

func (h *HRHandler) ListPayrollRuns(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	items, total, err := h.repo.ListPayrollRuns(r.Context(), page, perPage, period)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list payroll runs")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Payroll runs retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) GetPayrollRun(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	run, err := h.repo.GetPayrollRun(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Payroll run not found")
		return
	}
	if items, err := h.repo.GetPayrollItems(r.Context(), id); err == nil {
		run.Items = items
	}
	model.RespondSuccess(w, http.StatusOK, "Payroll run retrieved", run)
}

func (h *HRHandler) CreatePayrollRun(w http.ResponseWriter, r *http.Request) {
	var req model.CreatePayrollRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Period == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "period", Message: "is required (YYYY-MM)"}})
		return
	}
	item, err := h.repo.CreatePayrollRun(r.Context(), req.Period, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Payroll run not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Payroll run created", item)
}

func (h *HRHandler) CalculatePayrollRun(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.CalculatePayrollRun(r.Context(), id, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Payroll run not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payroll run calculated", item)
}

func (h *HRHandler) ApprovePayrollRun(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.ApprovePayrollRun(r.Context(), id, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Payroll run not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payroll run approved", item)
}

func (h *HRHandler) DisbursePayrollRun(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.DisbursePayrollRun(r.Context(), id, actorID(r))
	if err != nil {
		respondRepoError(w, err, "Payroll run not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payroll run disbursed (SIMULATED bank export)", item)
}

func (h *HRHandler) GetDisbursement(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetDisbursement(r.Context(), id)
	if err != nil {
		respondRepoError(w, err, "Disbursement not found")
		return
	}
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+item.Filename+"\"")
		w.Header().Set("X-Bank-Export-Simulated", "true")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(item.Content))
		return
	}
	model.RespondSuccess(w, http.StatusOK, "SIMULATED bank export retrieved", item)
}

// ---------- PAYSLIPS (ADMIN / HR / FINANCE) ----------

func (h *HRHandler) ListPayslips(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	workerID, _ := strconv.Atoi(r.URL.Query().Get("worker_id"))
	items, total, err := h.repo.ListPayslips(r.Context(), workerID, page, perPage)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list payslips")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Payslips retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) GetPayslip(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	item, err := h.repo.GetPayslip(r.Context(), id, 0)
	if err != nil {
		respondRepoError(w, err, "Payslip not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payslip retrieved", item)
}

// ---------- ESS PAYSLIPS ----------

func (h *HRHandler) MyPayslips(w http.ResponseWriter, r *http.Request) {
	worker, err := h.repo.EnsureWorkerForUser(r.Context(), middleware.GetUserIDFromContext(r.Context()))
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	page, perPage := model.GetPaginationParams(r)
	items, total, err := h.repo.ListPayslips(r.Context(), worker.ID, page, perPage)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list payslips")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Payslips retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) MyPayslip(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	worker, err := h.repo.EnsureWorkerForUser(r.Context(), middleware.GetUserIDFromContext(r.Context()))
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	item, err := h.repo.GetPayslip(r.Context(), id, worker.ID)
	if err != nil {
		respondRepoError(w, err, "Payslip not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payslip retrieved", item)
}
