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

type PurchaseOrderHandler struct {
	repo *repository.PurchaseRepo
}

func NewPurchaseOrderHandler(db *pgxpool.Pool) *PurchaseOrderHandler {
	return &PurchaseOrderHandler{repo: repository.NewPurchaseRepo(db)}
}

func (h *PurchaseOrderHandler) List(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	orders, total, err := h.repo.List(r.Context(), page, perPage, q, status)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list purchase orders")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Purchase orders retrieved", orders, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *PurchaseOrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreatePurchaseOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var errors []model.FieldError
	if req.SupplierID == 0 {
		errors = append(errors, model.FieldError{Field: "supplier_id", Message: "is required"})
	}
	if req.OrderDate == "" {
		errors = append(errors, model.FieldError{Field: "order_date", Message: "is required"})
	}
	if len(req.Items) == 0 {
		errors = append(errors, model.FieldError{Field: "items", Message: "at least one item is required"})
	}
	if len(errors) > 0 {
		model.RespondValidationError(w, "Validation failed", errors)
		return
	}

	userID := middleware.GetUserIDFromContext(r.Context())
	po, err := h.repo.Create(r.Context(), req, userID)
	if err != nil {
		respondRepoError(w, err, "Supplier not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Purchase order created", po)
}

func (h *PurchaseOrderHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	po, err := h.repo.FindByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Purchase order not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase order retrieved", po)
}

func (h *PurchaseOrderHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdatePurchaseOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	po, err := h.repo.Update(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Purchase order not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase order updated", po)
}

func (h *PurchaseOrderHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeletePurchaseOrder(r.Context(), id); err != nil {
		respondRepoError(w, err, "Purchase order not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase order deleted", nil)
}

func (h *PurchaseOrderHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Status == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "status", Message: "is required"}})
		return
	}
	if err := h.repo.UpdateStatus(r.Context(), id, req.Status); err != nil {
		respondRepoError(w, err, "Purchase order not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase order status updated", nil)
}

// ---- Goods Receipt Handler ----

type GoodsReceiptHandler struct {
	repo *repository.PurchaseRepo
}

func NewGoodsReceiptHandler(db *pgxpool.Pool) *GoodsReceiptHandler {
	return &GoodsReceiptHandler{repo: repository.NewPurchaseRepo(db)}
}

func (h *GoodsReceiptHandler) List(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	warehouseID := 0
	if wid := r.URL.Query().Get("warehouse_id"); wid != "" {
		warehouseID, _ = strconv.Atoi(wid)
	}
	receipts, total, err := h.repo.ListGoodsReceipts(r.Context(), page, perPage, q, warehouseID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list goods receipts")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Goods receipts retrieved", receipts, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *GoodsReceiptHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateGoodsReceiptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var errors []model.FieldError
	if req.POID == 0 {
		errors = append(errors, model.FieldError{Field: "po_id", Message: "is required"})
	}
	if req.WarehouseID == 0 {
		errors = append(errors, model.FieldError{Field: "warehouse_id", Message: "is required"})
	}
	if req.ReceiptDate == "" {
		errors = append(errors, model.FieldError{Field: "receipt_date", Message: "is required"})
	}
	if len(req.Items) == 0 {
		errors = append(errors, model.FieldError{Field: "items", Message: "at least one item is required"})
	}
	if len(errors) > 0 {
		model.RespondValidationError(w, "Validation failed", errors)
		return
	}

	userID := middleware.GetUserIDFromContext(r.Context())
	gr, err := h.repo.CreateGoodsReceipt(r.Context(), req, userID)
	if err != nil {
		respondRepoError(w, err, "Purchase order not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Goods receipt created", gr)
}

func (h *GoodsReceiptHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	gr, err := h.repo.FindGoodsReceiptByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Goods receipt not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Goods receipt retrieved", gr)
}

func (h *GoodsReceiptHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateGoodsReceiptRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	gr, err := h.repo.UpdateGoodsReceipt(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Goods receipt not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Goods receipt updated", gr)
}

func (h *GoodsReceiptHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeleteGoodsReceipt(r.Context(), id); err != nil {
		respondRepoError(w, err, "Goods receipt not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Goods receipt deleted", nil)
}

// ---- Purchase Return Handler ----

type PurchaseReturnHandler struct {
	repo *repository.PurchaseRepo
}

func NewPurchaseReturnHandler(db *pgxpool.Pool) *PurchaseReturnHandler {
	return &PurchaseReturnHandler{repo: repository.NewPurchaseRepo(db)}
}

func (h *PurchaseReturnHandler) List(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	warehouseID := 0
	if wid := r.URL.Query().Get("warehouse_id"); wid != "" {
		warehouseID, _ = strconv.Atoi(wid)
	}
	returns, total, err := h.repo.ListPurchaseReturns(r.Context(), page, perPage, q, warehouseID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list purchase returns")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Purchase returns retrieved", returns, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *PurchaseReturnHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreatePurchaseReturnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var errs []model.FieldError
	if req.POID == 0 {
		errs = append(errs, model.FieldError{Field: "po_id", Message: "is required"})
	}
	if req.ReturnDate == "" {
		errs = append(errs, model.FieldError{Field: "return_date", Message: "is required"})
	}
	if len(req.Items) == 0 {
		errs = append(errs, model.FieldError{Field: "items", Message: "at least one item is required"})
	}
	if len(errs) > 0 {
		model.RespondValidationError(w, "Validation failed", errs)
		return
	}

	userID := middleware.GetUserIDFromContext(r.Context())
	pr, err := h.repo.CreatePurchaseReturn(r.Context(), req, userID)
	if err != nil {
		respondRepoError(w, err, "Purchase order not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Purchase return created", pr)
}

func (h *PurchaseReturnHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	pr, err := h.repo.FindPurchaseReturnByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Purchase return not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase return retrieved", pr)
}

func (h *PurchaseReturnHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdatePurchaseReturnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	pr, err := h.repo.UpdatePurchaseReturn(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Purchase return not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase return updated", pr)
}

func (h *PurchaseReturnHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.DeletePurchaseReturn(r.Context(), id); err != nil {
		respondRepoError(w, err, "Purchase return not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase return deleted", nil)
}

func (h *PurchaseReturnHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Status == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "status", Message: "is required"}})
		return
	}
	userID := middleware.GetUserIDFromContext(r.Context())
	if err := h.repo.UpdatePurchaseReturnStatus(r.Context(), id, req.Status, userID); err != nil {
		respondRepoError(w, err, "Purchase return not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Purchase return status updated", nil)
}
