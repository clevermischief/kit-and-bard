package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/history"
)

func (a *accountHandlers) historyRetention(w http.ResponseWriter, _ *http.Request) {
	if a.opts.HistorySettings == nil {
		apiError(w, http.StatusServiceUnavailable, "history_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, a.opts.HistorySettings.Retention())
}

func (a *accountHandlers) saveHistoryRetention(w http.ResponseWriter, r *http.Request) {
	if a.opts.HistorySettings == nil {
		apiError(w, http.StatusServiceUnavailable, "history_unavailable")
		return
	}
	var change history.RetentionChange
	if !readJSON(w, r, &change) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	policy, err := a.opts.HistorySettings.ConfigureRetention(ctx, change)
	switch {
	case errors.Is(err, history.ErrRetentionInvalid):
		apiError(w, http.StatusBadRequest, "invalid_history_retention")
	case errors.Is(err, history.ErrRetentionConflict):
		apiError(w, http.StatusConflict, "history_retention_changed")
	case errors.Is(err, history.ErrRetentionConfirmation):
		apiError(w, http.StatusConflict, "history_retention_confirmation_required")
	case err != nil:
		apiError(w, http.StatusServiceUnavailable, "history_retention_not_saved")
	default:
		replyJSON(w, http.StatusOK, policy)
	}
}
