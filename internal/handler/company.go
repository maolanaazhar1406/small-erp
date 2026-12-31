package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/repository"
)

type CompanyHandler struct {
	repo *repository.CompanyRepo
}

func NewCompanyHandler(db *pgxpool.Pool) *CompanyHandler {
	return &CompanyHandler{repo: repository.NewCompanyRepo(db)}
}

// List mengembalikan company yang dapat diakses user saat ini.
func (h *CompanyHandler) List(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	companies, err := h.repo.ListByUser(r.Context(), userID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list companies")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Companies retrieved", companies)
}

// ListAll dipakai admin untuk kebutuhan konfigurasi lintas company.
func (h *CompanyHandler) ListAll(w http.ResponseWriter, r *http.Request) {
	companies, err := h.repo.ListAll(r.Context())
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list companies")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Companies retrieved", companies)
}

// Create membuat company baru dan memberi pembuat akses admin ke company tersebut.
func (h *CompanyHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateCompanyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.Code == "" || req.Name == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "code", Message: "is required"},
			{Field: "name", Message: "is required"},
		})
		return
	}
	company, err := h.repo.Create(r.Context(), req, middleware.GetUserIDFromContext(r.Context()))
	if err != nil {
		respondRepoError(w, err, "Company not found")
		return
	}
	model.RespondSuccess(w, http.StatusCreated, "Company created", company)
}

func (h *CompanyHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid company ID")
		return
	}
	company, err := h.repo.FindByID(r.Context(), id)
	if err != nil {
		model.RespondError(w, http.StatusNotFound, "Company not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Company retrieved", company)
}

func (h *CompanyHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid company ID")
		return
	}
	var req model.UpdateCompanyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	company, err := h.repo.Update(r.Context(), id, req)
	if err != nil {
		respondRepoError(w, err, "Company not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Company updated", company)
}

func (h *CompanyHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid company ID")
		return
	}
	var req model.AddCompanyMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.UserID <= 0 {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{{Field: "user_id", Message: "is required"}})
		return
	}
	if err := h.repo.AddMember(r.Context(), id, req); err != nil {
		respondRepoError(w, err, "Company not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Company member saved", nil)
}
