package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/config"
	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/repository"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	userRepo    *repository.UserRepo
	companyRepo *repository.CompanyRepo
	cfg         *config.Config
	session     *SessionHandler
}

func NewAuthHandler(db *pgxpool.Pool, cfg *config.Config) *AuthHandler {
	return &AuthHandler{
		userRepo:    repository.NewUserRepo(db),
		companyRepo: repository.NewCompanyRepo(db),
		cfg:         cfg,
		session:     NewSessionHandler(db, cfg),
	}
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req model.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Username == "" || req.Password == "" {
		model.RespondValidationError(w, "Validation failed", []model.FieldError{
			{Field: "username", Message: "is required"},
			{Field: "password", Message: "is required"},
		})
		return
	}

	user, err := h.userRepo.FindByUsername(r.Context(), req.Username)
	if err != nil {
		model.RespondError(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}

	if !user.IsActive {
		model.RespondError(w, http.StatusUnauthorized, "Account is inactive")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		model.RespondError(w, http.StatusUnauthorized, "Invalid credentials")
		return
	}

	var membership *model.CompanyAccess
	if req.CompanyID > 0 {
		membership, err = h.companyRepo.FindMembership(r.Context(), user.ID, req.CompanyID)
	} else {
		membership, err = h.companyRepo.FindDefaultMembership(r.Context(), user.ID)
	}
	if err != nil || membership == nil {
		model.RespondError(w, http.StatusForbidden, "No active company access for this user")
		return
	}

	companies, err := h.companyRepo.ListByUser(r.Context(), user.ID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load company access")
		return
	}

	permissions, err := h.userRepo.GetPermissionsByRoleID(r.Context(), membership.RoleID)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to get permissions")
		return
	}

	// Aktifkan role sesuai company yang dipilih.
	user.RoleID = membership.RoleID
	user.RoleName = membership.RoleName

	claims := buildAccessClaims(user, membership, companies, permissions, time.Now().Add(accessTTL))
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(h.cfg.JWTSecret))
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	// Refresh token: dipasang sebagai cookie HttpOnly.
	// Harus dipanggil sebelum RespondSuccess, karena header Set-Cookie hanya bisa dikirim sebelum body.
	if err := h.session.setRefreshCookie(w, user.ID, membership.ID); err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to create session")
		return
	}

	model.RespondSuccess(w, http.StatusOK, "Login successful", model.LoginResponse{
		Token:     tokenString,
		User:      *user,
		Company:   membership,
		Companies: companies,
	})
}

func buildAccessClaims(user *model.User, active *model.CompanyAccess, companies []model.CompanyAccess, permissions []string, expires time.Time) *middleware.Claims {
	claimCompanies := make([]middleware.CompanyAccess, 0, len(companies))
	for _, c := range companies {
		claimCompanies = append(claimCompanies, middleware.CompanyAccess{
			ID:       c.ID,
			Code:     c.Code,
			Name:     c.Name,
			RoleName: c.RoleName,
		})
	}
	now := time.Now()
	claims := &middleware.Claims{
		UserID:      user.ID,
		Username:    user.Username,
		Role:        active.RoleName,
		CompanyID:   active.ID,
		CompanyCode: active.Code,
		CompanyName: active.Name,
		Companies:   claimCompanies,
		Permissions: permissions,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expires),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	return claims
}
