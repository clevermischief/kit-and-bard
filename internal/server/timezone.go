package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/zone"
)

// ZoneSource is the household timezone that schedules and alerts follow.
type ZoneSource interface {
	Choice() zone.Choice
	Set(context.Context, string) (zone.Choice, error)
}

// TimezoneChange names an IANA timezone, or "" to follow the server's.
type TimezoneChange struct {
	Timezone string `json:"timezone"`
}

func (a *accountHandlers) timezone(w http.ResponseWriter, _ *http.Request) {
	if a.opts.Zone == nil {
		apiError(w, http.StatusServiceUnavailable, "timezone_unavailable")
		return
	}
	replyJSON(w, http.StatusOK, a.opts.Zone.Choice())
}

func (a *accountHandlers) saveTimezone(w http.ResponseWriter, r *http.Request) {
	if a.opts.Zone == nil {
		apiError(w, http.StatusServiceUnavailable, "timezone_unavailable")
		return
	}
	var change TimezoneChange
	if !readJSON(w, r, &change) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	choice, err := a.opts.Zone.Set(ctx, change.Timezone)
	switch {
	case errors.Is(err, zone.ErrInvalid):
		apiError(w, http.StatusBadRequest, "invalid_timezone")
	case err != nil:
		apiError(w, http.StatusServiceUnavailable, "timezone_not_saved")
	default:
		replyJSON(w, http.StatusOK, choice)
	}
}
