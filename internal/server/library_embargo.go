package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/library"
)

type embargoSource interface {
	SaveEmbargoPolicy(context.Context, library.EmbargoPolicy) error
	SetCardEmbargo(context.Context, library.GiftRef, int64, int64) error
}

type CardEmbargoChange struct {
	Gift     library.GiftRef `json:"gift"`
	Expected *int64          `json:"expected"`
	Release  string          `json:"release"`
	Date     string          `json:"date"`
}

func (a *accountHandlers) embargoPolicy(w http.ResponseWriter, r *http.Request) {
	var policy library.EmbargoPolicy
	if !readJSON(w, r, &policy) || !a.libraryAccess(w, r) {
		return
	}
	if !policy.Valid() {
		apiError(w, 400, "invalid_embargo_policy")
		return
	}
	source, ok := a.opts.Library.(embargoSource)
	if !ok {
		apiError(w, 503, "library_unavailable")
		return
	}
	if err := source.SaveEmbargoPolicy(r.Context(), policy); err != nil {
		quarantineError(w, err)
		return
	}
	a.listLibrary(w, r)
}

func (c CardEmbargoChange) deadline(location *time.Location, now time.Time) (int64, bool) {
	switch c.Release {
	case "manual":
		return -1, c.Date == ""
	case "play":
		return 0, c.Date == ""
	case "date":
		at, err := time.ParseInLocation(time.DateOnly, c.Date, location)
		return at.UnixMilli(), err == nil && at.After(now)
	default:
		return 0, false
	}
}

func (a *accountHandlers) cardEmbargo(w http.ResponseWriter, r *http.Request) {
	var change CardEmbargoChange
	if !readJSON(w, r, &change) || !a.libraryAccess(w, r) {
		return
	}
	reveal, valid := change.deadline(a.householdLocation(), a.opts.Now())
	if !valid || !validGift(change.Gift) || change.Expected == nil || *change.Expected < -2 {
		apiError(w, 400, "invalid_card_embargo")
		return
	}
	source, ok := a.opts.Library.(embargoSource)
	if !ok {
		apiError(w, 503, "library_unavailable")
		return
	}
	if err := source.SetCardEmbargo(r.Context(), change.Gift, *change.Expected, reveal); err != nil {
		quarantineError(w, err)
		return
	}
	a.listLibrary(w, r)
}
