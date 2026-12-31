package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/listeners"
)

// HeardSource keeps who listened to history entries.
type HeardSource interface {
	HeardBetween(ctx context.Context, from, to time.Time) ([]listeners.Heard, error)
	SaveHeard(ctx context.Context, entries []string, ids []int64, now time.Time) error
}

// HeardList is the saved corrections for entries that started in the range; an entry not
// listed is guessed from the children linked to its player.
type HeardList struct {
	Entries []listeners.Heard `json:"entries"`
}

// HeardInput sets the listeners of every entry of one listening session.
type HeardInput struct {
	Entries   []string `json:"entries"`
	Listeners []int64  `json:"listeners"`
}

func (a *accountHandlers) mountHeard(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/history/listeners/sessions", a.require(true, http.HandlerFunc(a.heardSessions)))
	mux.Handle("GET /api/v1/history/listeners", a.require(true, http.HandlerFunc(a.heardBetween)))
	mux.Handle("PUT /api/v1/history/listeners", a.require(true, http.HandlerFunc(a.saveHeard)))
}

func (a *accountHandlers) heardBetween(w http.ResponseWriter, r *http.Request) {
	if a.opts.Heard == nil {
		apiError(w, http.StatusServiceUnavailable, "listeners_unavailable")
		return
	}
	from, errFrom := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	to, errTo := strconv.ParseInt(r.URL.Query().Get("to"), 10, 64)
	if errFrom != nil || errTo != nil || from < 0 || to < 0 {
		apiError(w, http.StatusBadRequest, "invalid_range")
		return
	}
	entries, err := a.opts.Heard.HeardBetween(r.Context(), time.UnixMilli(from), time.UnixMilli(to))
	if err != nil {
		heardError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, HeardList{Entries: entries})
}

func (a *accountHandlers) saveHeard(w http.ResponseWriter, r *http.Request) {
	var input HeardInput
	if a.opts.Heard == nil {
		apiError(w, http.StatusServiceUnavailable, "listeners_unavailable")
		return
	}
	if !readJSON(w, r, &input) {
		return
	}
	if err := a.opts.Heard.SaveHeard(r.Context(), input.Entries, input.Listeners, a.opts.Now()); err != nil {
		heardError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func heardError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, listeners.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_listeners")
	case errors.Is(err, listeners.ErrNotFound):
		apiError(w, http.StatusNotFound, "history_entry_not_found")
	default:
		apiError(w, http.StatusServiceUnavailable, "listeners_unavailable")
	}
}
