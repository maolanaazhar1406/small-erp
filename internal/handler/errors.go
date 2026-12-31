package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/user/small-erp/internal/model"
)

// respondRepoError maps repository/domain errors to appropriate HTTP status codes.
func respondRepoError(w http.ResponseWriter, err error, notFoundMessage string) {
	if err == nil {
		return
	}
	msg := err.Error()
	lower := strings.ToLower(msg)

	if errors.Is(err, pgx.ErrNoRows) || strings.Contains(lower, "not found") {
		if notFoundMessage == "" {
			notFoundMessage = msg
		}
		model.RespondError(w, http.StatusNotFound, notFoundMessage)
		return
	}

	conflictMarkers := []string{
		"already exists",
		"already been",
		"already finalized",
		"already processed",
		"already paid",
		"already been processed",
		"cannot delete",
		"cannot be deleted",
		"cannot update",
		"cannot be modified",
		"can only update",
		"can only delete",
		"existing transactions",
		"invalid status transition",
		"cannot transition",
		"is still used",
		"has been used",
		"has payments",
		"has returns",
		"must be in",
		"must be approved",
		"exceeds remaining",
		"exceeds ordered",
	}
	for _, marker := range conflictMarkers {
		if strings.Contains(lower, marker) {
			model.RespondError(w, http.StatusConflict, msg)
			return
		}
	}

	model.RespondError(w, http.StatusBadRequest, msg)
}
