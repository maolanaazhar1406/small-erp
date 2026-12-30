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

type FinanceHandler struct {
	repo *repository.FinanceRepo
}

func NewFinanceHandler(db *pgxpool.Pool) *FinanceHandler {
	return &FinanceHandler{repo: repository.NewFinanceRepo(db)}
}

// ---- Chart of Accounts ----

func (h *FinanceHandler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := h.repo.ListAccounts(r.Context())
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list accounts")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Accounts retrieved", accounts)
}

func (h *FinanceHandler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	var req model.CreateAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	var errors []model.FieldError
	if req.Code == "" {
		errors = append(errors, model.FieldError{Field: "code", Message: "is required"})
	}
	if req.Name == "" {
		errors = append(errors, model.FieldError{Field: "name", Message: "is required"})
	}
	if req.AccountType == "" {
		errors = append(errors, model.FieldError{Field: "account_type", Message: "is required"})
	}
	if len(errors) > 0 {
		model.RespondValidationError(w, "Validation failed", errors)
		return
	}
	account, err := h.repo.CreateAccount(r.Context(), req)
	if err != nil {
		respondRepoError(w, err, "")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Account created", account)
}

func (h *FinanceHandler) GetAccount(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	account, err := h.repo.FindAccountByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Account not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Account retrieved", account)
}

func (h *FinanceHandler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	account, err := h.repo.UpdateAccount(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Account not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Account updated", account)
}

func (h *FinanceHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeleteAccount(r.Context(), id); err != nil {
		respondRepoError(w, err, "Account not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Account deleted", nil)
}

// ---- Journal Entries ----

func (h *FinanceHandler) ListJournalEntries(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	entries, total, err := h.repo.ListJournalEntries(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list journal entries")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Journal entries retrieved", entries, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *FinanceHandler) CreateJournalEntry(w http.ResponseWriter, r *http.Request) {
	var req model.CreateJournalEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.EntryDate == "" || len(req.Lines) < 2 {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "entry_date", Message: "is required"},
			{Field: "lines", Message: "at least 2 lines required"},
		})
		return
	}
	userID := middleware.GetUserIDFromContext(r.Context())
	entry, err := h.repo.CreateJournalEntry(r.Context(), req, userID)
	if err != nil {
		respondRepoError(w, err, "Account not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Journal entry created", entry)
}

func (h *FinanceHandler) GetJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	entry, err := h.repo.FindJournalEntryByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Journal entry not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Journal entry retrieved", entry)
}

func (h *FinanceHandler) UpdateJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.CreateJournalEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	entry, err := h.repo.UpdateJournalEntry(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Journal entry not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Journal entry updated", entry)
}

func (h *FinanceHandler) DeleteJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeleteJournalEntry(r.Context(), id); err != nil {
		respondRepoError(w, err, "Journal entry not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Journal entry deleted", nil)
}

// ---- Opening Balance ----

func (h *FinanceHandler) ListOpeningBalances(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	list, total, err := h.repo.ListOpeningBalances(r.Context(), page, perPage)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Gagal mengambil data saldo awal")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Saldo awal berhasil diambil", list,
		&model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *FinanceHandler) CreateOpeningBalance(w http.ResponseWriter, r *http.Request) {
	var req model.CreateOpeningBalanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Request body tidak valid")
		return
	}

	var errs []model.FieldError
	if req.EntryDate == "" {
		errs = append(errs, model.FieldError{Field: "entry_date", Message: "wajib diisi (format: YYYY-MM-DD)"})
	}
	if len(req.Lines) < 2 {
		errs = append(errs, model.FieldError{Field: "lines", Message: "minimal 2 baris (misalnya: Cash debit, Owner Equity kredit)"})
	}
	if len(errs) > 0 {
		model.RespondValidationError(w, "Validasi gagal", errs)
		return
	}

	userID := middleware.GetUserIDFromContext(r.Context())
	result, err := h.repo.CreateOpeningBalance(r.Context(), req, userID)
	if err != nil {
		respondRepoError(w, err, "Account not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Saldo awal berhasil disimpan", result)
}

func (h *FinanceHandler) GetOpeningBalance(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	entry, err := h.repo.FindOpeningBalanceByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Saldo awal tidak ditemukan")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Saldo awal berhasil diambil", entry)
}

func (h *FinanceHandler) UpdateOpeningBalance(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateOpeningBalanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Request body tidak valid")
		return
	}
	var errs []model.FieldError
	if req.EntryDate == "" {
		errs = append(errs, model.FieldError{Field: "entry_date", Message: "wajib diisi (format: YYYY-MM-DD)"})
	}
	if len(req.Lines) < 2 {
		errs = append(errs, model.FieldError{Field: "lines", Message: "minimal 2 baris (misalnya: Cash debit, Owner Equity kredit)"})
	}
	if len(errs) > 0 {
		model.RespondValidationError(w, "Validasi gagal", errs)
		return
	}
	entry, err := h.repo.UpdateOpeningBalance(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Saldo awal tidak ditemukan")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Saldo awal berhasil diperbarui", entry)
}

func (h *FinanceHandler) DeleteOpeningBalance(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeleteOpeningBalance(r.Context(), id); err != nil {
		respondRepoError(w, err, "Saldo awal tidak ditemukan")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Saldo awal berhasil dihapus", nil)
}

// ---- AP / AR ----

func (h *FinanceHandler) ListAP(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	aps, total, err := h.repo.ListAP(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list accounts payable")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Accounts payable retrieved", aps, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *FinanceHandler) ListAR(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	ars, total, err := h.repo.ListAR(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list accounts receivable")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Accounts receivable retrieved", ars, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

// ---- Payment Handler ----

type PaymentHandler struct {
	repo *repository.FinanceRepo
}

func NewPaymentHandler(db *pgxpool.Pool) *PaymentHandler {
	return &PaymentHandler{repo: repository.NewFinanceRepo(db)}
}

func (h *PaymentHandler) List(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	payments, total, err := h.repo.ListPayments(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list payments")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Payments retrieved", payments, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *PaymentHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreatePaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var errors []model.FieldError
	if req.PaymentType == "" {
		errors = append(errors, model.FieldError{Field: "payment_type", Message: "is required (payable or receivable)"})
	}
	if req.ReferenceID == 0 {
		errors = append(errors, model.FieldError{Field: "reference_id", Message: "is required"})
	}
	if req.Amount <= 0 {
		errors = append(errors, model.FieldError{Field: "amount", Message: "must be greater than 0"})
	}
	if req.PaymentDate == "" {
		errors = append(errors, model.FieldError{Field: "payment_date", Message: "is required"})
	}
	if len(errors) > 0 {
		model.RespondValidationError(w, "Validation failed", errors)
		return
	}

	if req.PaymentMethod == "" {
		req.PaymentMethod = "cash"
	}

	userID := middleware.GetUserIDFromContext(r.Context())
	payment, err := h.repo.CreatePayment(r.Context(), req, userID)
	if err != nil {
		respondRepoError(w, err, "Accounts payable/receivable not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Payment processed", payment)
}

func (h *PaymentHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	payment, err := h.repo.FindPaymentByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Payment not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payment retrieved", payment)
}

func (h *PaymentHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdatePaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	payment, err := h.repo.UpdatePayment(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Payment not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payment updated", payment)
}

func (h *PaymentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeletePayment(r.Context(), id); err != nil {
		respondRepoError(w, err, "Payment not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payment deleted", nil)
}

func (h *PaymentHandler) Approve(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	userID := middleware.GetUserIDFromContext(r.Context())
	payment, err := h.repo.ApprovePayment(r.Context(), id, userID)
	if err != nil {
		respondRepoError(w, err, "Payment not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Payment approved", payment)
}

// ---- Return Refund Handler ----

type ReturnRefundHandler struct {
	repo *repository.FinanceRepo
}

func NewReturnRefundHandler(db *pgxpool.Pool) *ReturnRefundHandler {
	return &ReturnRefundHandler{repo: repository.NewFinanceRepo(db)}
}

func (h *ReturnRefundHandler) List(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	returnType := strings.TrimSpace(r.URL.Query().Get("return_type"))
	refunds, total, err := h.repo.ListReturnRefunds(r.Context(), page, perPage, q, returnType)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list return refunds")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Return refunds retrieved", refunds, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *ReturnRefundHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateReturnRefundRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var errs []model.FieldError
	if req.ReturnType == "" {
		errs = append(errs, model.FieldError{Field: "return_type", Message: "is required (purchase_return or sales_return)"})
	}
	if req.ReferenceID == 0 {
		errs = append(errs, model.FieldError{Field: "reference_id", Message: "is required"})
	}
	if req.Amount <= 0 {
		errs = append(errs, model.FieldError{Field: "amount", Message: "must be greater than 0"})
	}
	if req.RefundDate == "" {
		errs = append(errs, model.FieldError{Field: "refund_date", Message: "is required"})
	}
	if len(errs) > 0 {
		model.RespondValidationError(w, "Validation failed", errs)
		return
	}

	userID := middleware.GetUserIDFromContext(r.Context())
	rr, err := h.repo.CreateReturnRefund(r.Context(), req, userID)
	if err != nil {
		respondRepoError(w, err, "Return not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Return refund processed", rr)
}

func (h *ReturnRefundHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	rr, err := h.repo.FindReturnRefundByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Return refund not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Return refund retrieved", rr)
}

func (h *ReturnRefundHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateReturnRefundRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	rr, err := h.repo.UpdateReturnRefund(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Return refund not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Return refund updated", rr)
}

func (h *ReturnRefundHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeleteReturnRefund(r.Context(), id); err != nil {
		respondRepoError(w, err, "Return refund not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Return refund deleted", nil)
}
