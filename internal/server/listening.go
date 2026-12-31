package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listening"
)

// ListeningSource is Stats, In review and their settings.
type ListeningSource interface {
	Report(context.Context, listening.Query) (listening.ListeningReport, error)
	Settings() listening.ListeningSettingsView
	Configure(context.Context, listening.ListeningSettingsChange) (listening.ListeningSettingsView, error)
}

func (a *accountHandlers) mountListening(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/listening/video", a.require(true, http.HandlerFunc(a.reviewWidths)))
	mux.Handle("POST /api/v1/listening/video", a.require(true, http.HandlerFunc(a.renderReview)))
	mux.Handle("GET /api/v1/listening/report", a.require(true, a.listeningReady(a.listeningReport)))
	mux.Handle("GET /api/v1/listening/settings", a.require(true, a.listeningReady(a.listeningSettings)))
	mux.Handle("PUT /api/v1/listening/settings", a.require(true, a.listeningReady(a.saveListeningSettings)))
}

func (a *accountHandlers) listeningReady(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.opts.Listening == nil {
			apiError(w, http.StatusServiceUnavailable, "listening_unavailable")
			return
		}
		next(w, r)
	})
}

// listeningReport takes household days: first_day and last_day, both included. Without them
// it is the seven days to today.
func (a *accountHandlers) listeningReport(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	today := a.opts.Now().In(a.activityLocation()).Format(time.DateOnly)
	q := listening.Query{First: params.Get("first_day"), Last: params.Get("last_day"), Kind: params.Get("kind"), Player: params.Get("player")}
	if q.First == "" && q.Last == "" {
		q.First, q.Last = listening.AddDays(today, -6), today
	}
	if raw := params.Get("listener"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			apiError(w, http.StatusBadRequest, "invalid_listening_period")
			return
		}
		q.Listener = id
	}
	if len(q.Player) > 128 || q.First > today {
		apiError(w, http.StatusBadRequest, "invalid_listening_period")
		return
	}
	// The first report after an upgrade counts back over the whole History.
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	report, err := a.opts.Listening.Report(ctx, q)
	switch {
	case errors.Is(err, listening.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_listening_period")
	case err != nil:
		if !errors.Is(err, history.ErrReportTooLarge) {
			a.logger.ErrorContext(r.Context(), "listening report failed", "err", err)
		}
		historyReadError(w, err)
	default:
		replyCompressedJSON(w, r, http.StatusOK, report)
	}
}

func (a *accountHandlers) listeningSettings(w http.ResponseWriter, _ *http.Request) {
	replyJSON(w, http.StatusOK, a.opts.Listening.Settings())
}

func (a *accountHandlers) saveListeningSettings(w http.ResponseWriter, r *http.Request) {
	var change listening.ListeningSettingsChange
	if !readJSON(w, r, &change) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	view, err := a.opts.Listening.Configure(ctx, change)
	switch {
	case errors.Is(err, listening.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_listening_settings")
	case errors.Is(err, listening.ErrConflict):
		apiError(w, http.StatusConflict, "listening_settings_changed")
	case errors.Is(err, listening.ErrConfirm):
		apiError(w, http.StatusConflict, "listening_confirmation_required")
	case err != nil:
		apiError(w, http.StatusServiceUnavailable, "listening_settings_not_saved")
	default:
		replyJSON(w, http.StatusOK, view)
	}
}
