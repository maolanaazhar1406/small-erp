package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/user/small-erp/internal/middleware"
	"github.com/user/small-erp/internal/model"
)

func (h *HRHandler) ESSProfile(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	profile, err := h.repo.GetESSProfile(r.Context(), userID)
	if err != nil {
		respondRepoError(w, err, "Employee profile not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "ESS profile retrieved", profile)
}

func (h *HRHandler) UpdateESSProfile(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	var req model.ESSProfileUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		model.RespondError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	profile, err := h.repo.UpdateESSProfile(r.Context(), userID, req)
	if err != nil {
		respondRepoError(w, err, "Employee profile not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "ESS profile updated", profile)
}

func (h *HRHandler) ESSSummary(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	profile, err := h.repo.GetESSProfile(r.Context(), userID)
	if err != nil {
		respondRepoError(w, err, "Employee profile not found")
		return
	}
	summary := model.ESSSummary{Profile: *profile}

	if ts, err := h.repo.TodayTimesheet(r.Context(), profile.Worker.ID); err == nil {
		summary.Today = ts
	} else if !errors.Is(err, pgx.ErrNoRows) {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load today's attendance")
		return
	}
	if balances, err := h.repo.GetLeaveBalances(r.Context(), profile.Worker.ID); err == nil {
		summary.LeaveBalances = balances
	} else {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load leave balances")
		return
	}
	if ps, err := h.repo.LatestPayslip(r.Context(), profile.Worker.ID); err == nil {
		summary.LatestPayslip = ps
	} else if !errors.Is(err, pgx.ErrNoRows) {
		model.RespondError(w, http.StatusInternalServerError, "Failed to load latest payslip")
		return
	}
	if count, err := h.repo.UnreadNotificationCount(r.Context(), userID); err == nil {
		summary.UnreadCount = count
	}
	if perms, ok := r.Context().Value(middleware.PermissionsKey).([]string); ok {
		summary.Permissions = perms
	}
	model.RespondSuccess(w, http.StatusOK, "ESS summary retrieved", summary)
}

// ---------- NOTIFICATIONS ----------

func (h *HRHandler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	page, perPage := model.GetPaginationParams(r)
	unreadOnly := r.URL.Query().Get("unread") == "1" || r.URL.Query().Get("unread") == "true"
	items, total, err := h.repo.ListNotifications(r.Context(), userID, unreadOnly, page, perPage)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list notifications")
		return
	}
	model.RespondSuccessWithMeta(w, http.StatusOK, "Notifications retrieved", items, &model.Meta{Page: page, PerPage: perPage, Total: total})
}

func (h *HRHandler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	id, ok := parseURLID(w, r, "id")
	if !ok {
		return
	}
	userID := middleware.GetUserIDFromContext(r.Context())
	if err := h.repo.MarkNotificationRead(r.Context(), id, userID); err != nil {
		respondRepoError(w, err, "Notification not found")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Notification marked as read", nil)
}

func (h *HRHandler) MarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	if err := h.repo.MarkAllNotificationsRead(r.Context(), userID); err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to update notifications")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "All notifications marked as read", nil)
}

// ---------- OUTBOX OBSERVABILITY ----------

func (h *HRHandler) ListOutboxEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.repo.ListOutboxEvents(r.Context(), r.URL.Query().Get("status"), limit)
	if err != nil {
		model.RespondError(w, http.StatusInternalServerError, "Failed to list outbox events")
		return
	}
	model.RespondSuccess(w, http.StatusOK, "Outbox events retrieved", items)
}
