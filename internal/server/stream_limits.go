package server

import (
	"context"
	"errors"
	"net/http"

	"kitandbard/internal/streamwatch"
	"kitandbard/internal/yoto"
)

// StreamLimitSource stores per-card stream limits.
type StreamLimitSource interface {
	Limit(card string) int
	SetLimit(ctx context.Context, card string, minutes int) error
}

// StreamLimit is a card's stream time limit in minutes; 0 means none.
type StreamLimit struct {
	Minutes int `json:"minutes"`
}

func (a *accountHandlers) streamLimit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if a.opts.StreamLimits == nil || !yoto.ValidCardID(id) {
		apiError(w, 404, "card_not_available")
		return
	}
	replyJSON(w, http.StatusOK, StreamLimit{Minutes: a.opts.StreamLimits.Limit(id)})
}

func (a *accountHandlers) saveStreamLimit(w http.ResponseWriter, r *http.Request) {
	var input StreamLimit
	if !readJSON(w, r, &input) {
		return
	}
	id := r.PathValue("id")
	if a.opts.StreamLimits == nil || !yoto.ValidCardID(id) {
		apiError(w, 404, "card_not_available")
		return
	}
	if err := a.opts.StreamLimits.SetLimit(r.Context(), id, input.Minutes); err != nil {
		if errors.Is(err, streamwatch.ErrInvalidLimit) {
			apiError(w, 400, "invalid_stream_limit")
			return
		}
		apiError(w, 503, "settings_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, StreamLimit{Minutes: a.opts.StreamLimits.Limit(id)})
}
