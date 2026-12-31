package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/config"
	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
	"github.com/user/small-erp/internal/repository"
)

const (
	accessTTL         = 15 * time.Minute
	refreshTTL        = 7 * 24 * time.Hour
	refreshCookieName = "erp_refresh"
	refreshCookiePath = "/api/v1/auth"
)

type SessionHandler struct {
	db          *pgxpool.Pool
	cfg         *config.Config
	companyRepo *repository.CompanyRepo
}

func NewSessionHandler(db *pgxpool.Pool, cfg *config.Config) *SessionHandler {
	return &SessionHandler{db: db, cfg: cfg, companyRepo: repository.NewCompanyRepo(db)}
}

// refreshClaims menyimpan user ID dan company aktif di Subject/CompanyID.
type refreshClaims struct {
	CompanyID int `json:"company_id,omitempty"`
	jwt.RegisteredClaims
}

type sessionUser struct {
	ID          int64
	Username    string
	Role        string
	Permissions []string
	Company     *model.CompanyAccess
	Companies   []model.CompanyAccess
}

// Secret refresh dibuat berbeda dari access token,
// supaya refresh token tidak bisa dipakai sebagai access token.
func (h *SessionHandler) refreshKey() []byte {
	return []byte(h.cfg.JWTSecret + ":refresh")
}

// setRefreshCookie membuat refresh token baru dan memasangnya sebagai cookie HttpOnly.
func (h *SessionHandler) setRefreshCookie(w http.ResponseWriter, userID, companyID int) error {
	now := time.Now()
	claims := refreshClaims{
		CompanyID: companyID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprint(userID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(refreshTTL)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(h.refreshKey())
	if err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    signed,
		Path:     refreshCookiePath,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false, // ubah ke true jika memakai HTTPS
		MaxAge:   int(refreshTTL.Seconds()),
	})
	return nil
}

func (h *SessionHandler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// loadUser mengambil data terbaru dari database, termasuk membership & permission.
func (h *SessionHandler) loadUser(ctx context.Context, id int64, companyID int) (*sessionUser, error) {
	var username string
	if err := h.db.QueryRow(ctx, `SELECT username FROM erp.users WHERE id = $1 AND is_active = TRUE`, id).Scan(&username); err != nil {
		return nil, err
	}

	var membership *model.CompanyAccess
	var err error
	if companyID > 0 {
		membership, err = h.companyRepo.FindMembership(ctx, int(id), companyID)
	} else {
		membership, err = h.companyRepo.FindDefaultMembership(ctx, int(id))
	}
	if err != nil {
		return nil, err
	}

	rows, err := h.db.Query(ctx, `
		SELECT p.name FROM erp.permissions p
		JOIN erp.role_permissions rp ON rp.permission_id = p.id
		WHERE rp.role_id = $1
		ORDER BY p.name`, membership.RoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	permissions := make([]string, 0)
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		permissions = append(permissions, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	companies, err := h.companyRepo.ListByUser(ctx, int(id))
	if err != nil {
		return nil, err
	}

	return &sessionUser{
		ID:          id,
		Username:    username,
		Role:        membership.RoleName,
		Permissions: permissions,
		Company:     membership,
		Companies:   companies,
	}, nil
}

func (h *SessionHandler) signAccess(su *sessionUser) (string, error) {
	user := &model.User{ID: int(su.ID), Username: su.Username, RoleID: su.Company.RoleID, RoleName: su.Role}
	claims := buildAccessClaims(user, su.Company, su.Companies, su.Permissions, time.Now().Add(accessTTL))
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(h.cfg.JWTSecret))
}

// POST /api/v1/auth/refresh (publik, dibaca dari cookie)
func (h *SessionHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(refreshCookieName)
	if err != nil {
		sessionJSON(w, http.StatusUnauthorized, false, "Sesi tidak ditemukan, silakan login", nil)
		return
	}

	claims := &refreshClaims{}
	tok, err := jwt.ParseWithClaims(c.Value, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrTokenSignatureInvalid
		}
		return h.refreshKey(), nil
	})
	if err != nil || !tok.Valid {
		h.clearRefreshCookie(w)
		sessionJSON(w, http.StatusUnauthorized, false, "Sesi tidak valid, silakan login", nil)
		return
	}

	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		h.clearRefreshCookie(w)
		sessionJSON(w, http.StatusUnauthorized, false, "Sesi tidak valid, silakan login", nil)
		return
	}

	// Data diambil ulang dari database, jadi perubahan role/company langsung berlaku.
	su, err := h.loadUser(r.Context(), userID, claims.CompanyID)
	if err != nil {
		h.clearRefreshCookie(w)
		sessionJSON(w, http.StatusUnauthorized, false, "Sesi tidak valid, silakan login", nil)
		return
	}

	access, err := h.signAccess(su)
	if err != nil {
		sessionJSON(w, http.StatusInternalServerError, false, "Gagal membuat token", nil)
		return
	}

	// Rotasi: refresh token lama diganti yang baru dengan company aktif.
	if err := h.setRefreshCookie(w, int(userID), su.Company.ID); err != nil {
		sessionJSON(w, http.StatusInternalServerError, false, "Gagal membuat sesi", nil)
		return
	}

	sessionJSON(w, http.StatusOK, true, "Token refreshed", map[string]any{"token": access})
}

// POST /api/v1/auth/switch-company (protected)
func (h *SessionHandler) SwitchCompany(w http.ResponseWriter, r *http.Request) {
	var req model.SwitchCompanyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CompanyID <= 0 {
		model.RespondError(w, http.StatusBadRequest, "company_id is required")
		return
	}
	userID := middleware.GetUserIDFromContext(r.Context())
	if userID <= 0 {
		model.RespondError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	su, err := h.loadUser(r.Context(), int64(userID), req.CompanyID)
	if err != nil {
		model.RespondError(w, http.StatusForbidden, "No active access to the selected company")
		return
	}
	access, err := h.signAccess(su)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}
	if err := h.setRefreshCookie(w, userID, su.Company.ID); err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to update session")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Company switched", map[string]any{
		"token":   access,
		"company": su.Company,
	})
}

// POST /api/v1/auth/logout (publik)
func (h *SessionHandler) Logout(w http.ResponseWriter, r *http.Request) {
	h.clearRefreshCookie(w)
	sessionJSON(w, http.StatusOK, true, "Logged out", nil)
}

func sessionJSON(w http.ResponseWriter, status int, success bool, message string, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": success,
		"message": message,
		"data":    data,
	})
}
