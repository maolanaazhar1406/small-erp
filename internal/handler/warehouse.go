package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/repository"
)

type WarehouseHandler struct {
	repo *repository.WarehouseRepo
}

func NewWarehouseHandler(db *pgxpool.Pool) *WarehouseHandler {
	return &WarehouseHandler{repo: repository.NewWarehouseRepo(db)}
}

func (h *WarehouseHandler) List(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	warehouses, total, err := h.repo.List(r.Context(), page, perPage, q)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list warehouses")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Warehouses retrieved", warehouses, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *WarehouseHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateWarehouseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var errs []model.FieldError
	if strings.TrimSpace(req.Code) == "" {
		errs = append(errs, model.FieldError{Field: "code", Message: "is required"})
	}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, model.FieldError{Field: "name", Message: "is required"})
	}
	if len(errs) > 0 {
		model.RespondValidationError(w, "Validation failed", errs)
		return
	}

	wh, err := h.repo.Create(r.Context(), req)
	if err != nil {
		model.RespondError(w, http.StatusConflict, err.Error())
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Warehouse created", wh)
}

func (h *WarehouseHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	wh, err := h.repo.FindByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Warehouse not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Warehouse retrieved", wh)
}

func (h *WarehouseHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateWarehouseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	wh, err := h.repo.Update(r.Context(), id, req)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			model.RespondError(w, http.StatusConflict, err.Error())
			return
		}
		if strings.Contains(err.Error(), "not found") {
			model.RespondError(w, http.StatusNotFound, err.Error())
			return
		}
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Warehouse updated", wh)
}

func (h *WarehouseHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	if err := h.repo.Delete(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "existing transactions") {
			model.RespondError(w, http.StatusConflict, err.Error())
			return
		}
		if strings.Contains(err.Error(), "not found") {
			model.RespondError(w, http.StatusNotFound, err.Error())
			return
		}
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Warehouse deleted", nil)
}
