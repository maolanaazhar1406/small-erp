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

type TaxHandler struct {
	repo *repository.TaxRepo
}

func NewTaxHandler(db *pgxpool.Pool) *TaxHandler {
	return &TaxHandler{repo: repository.NewTaxRepo(db)}
}

func (h *TaxHandler) List(w http.ResponseWriter, r *http.Request) {
	page, perPage := model.GetPaginationParams(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	taxType := strings.TrimSpace(r.URL.Query().Get("tax_type"))
	activeDate := strings.TrimSpace(r.URL.Query().Get("date"))

	taxes, total, err := h.repo.List(r.Context(), page, perPage, q, taxType, activeDate)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list tax rates")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Tax rates retrieved", taxes, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *TaxHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateTaxRateRequest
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
	if strings.TrimSpace(req.EffectiveFrom) == "" {
		errs = append(errs, model.FieldError{Field: "effective_from", Message: "is required"})
	}
	if len(errs) > 0 {
		model.RespondValidationError(w, "Validation failed", errs)
		return
	}

	tax, err := h.repo.Create(r.Context(), req)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			model.RespondError(w, http.StatusConflict, err.Error())
			return
		}
		model.RespondError(w, http.StatusBadRequest, err.Error())
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Tax rate created", tax)
}

func (h *TaxHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	tax, err := h.repo.FindByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Tax rate not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Tax rate retrieved", tax)
}

func (h *TaxHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	var req model.UpdateTaxRateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	tax, err := h.repo.Update(r.Context(), id, req)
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
	model.RespondSuccess(w, http.StatusOK, "Tax rate updated", tax)
}

func (h *TaxHandler) Delete(w http.ResponseWriter, r *http.Request) {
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
	model.RespondSuccess(w, http.StatusOK, "Tax rate deleted", nil)
}
