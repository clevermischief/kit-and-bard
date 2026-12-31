package server

import (
	"context"
	"errors"
	"net/http"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

type quarantineSource interface {
	SetQuarantine(context.Context, bool) error
	ReleaseGifts(context.Context, []library.GiftRef) error
	HoldGifts(context.Context, []library.GiftRef) error
	GiftTitle(context.Context, library.GiftRef) (string, error)
	HeldCards(context.Context) ([]yoto.LibraryCard, error)
}

type QuarantineChange struct {
	Enabled *bool             `json:"enabled"`
	Release []library.GiftRef `json:"release"`
}

type QuarantineTitle struct {
	Title string `json:"title"`
}

// QuarantinedCards is the embargoed cards as the card scanner needs them.
type QuarantinedCards struct {
	Cards []yoto.LibraryCard `json:"cards"`
}

func (a *accountHandlers) changeQuarantine(w http.ResponseWriter, r *http.Request) {
	var change QuarantineChange
	if !readJSON(w, r, &change) || !a.libraryAccess(w, r) {
		return
	}
	if (change.Enabled == nil) == (len(change.Release) == 0) || len(change.Release) > 500 {
		apiError(w, 400, "invalid_quarantine_change")
		return
	}
	for _, gift := range change.Release {
		if !validGift(gift) {
			apiError(w, 400, "invalid_quarantine_change")
			return
		}
	}
	source, ok := a.opts.Library.(quarantineSource)
	if !ok {
		apiError(w, 503, "library_unavailable")
		return
	}
	var err error
	if change.Enabled != nil {
		err = source.SetQuarantine(r.Context(), *change.Enabled)
	} else {
		err = source.ReleaseGifts(r.Context(), change.Release)
	}
	if err != nil {
		quarantineError(w, err)
		return
	}
	a.listLibrary(w, r)
}

func (a *accountHandlers) holdQuarantinedCards(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Cards []library.GiftRef `json:"cards"`
	}
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	if len(input.Cards) == 0 || len(input.Cards) > 500 {
		apiError(w, 400, "invalid_quarantine_change")
		return
	}
	for _, gift := range input.Cards {
		if !validGift(gift) {
			apiError(w, 400, "invalid_quarantine_change")
			return
		}
	}
	source, ok := a.opts.Library.(quarantineSource)
	if !ok {
		apiError(w, 503, "library_unavailable")
		return
	}
	if err := source.HoldGifts(r.Context(), input.Cards); err != nil {
		quarantineError(w, err)
		return
	}
	a.listLibrary(w, r)
}

func (a *accountHandlers) quarantinedTitle(w http.ResponseWriter, r *http.Request) {
	var gift library.GiftRef
	if !readJSON(w, r, &gift) || !a.libraryAccess(w, r) {
		return
	}
	if !validGift(gift) {
		apiError(w, 400, "invalid_quarantine_change")
		return
	}
	source, ok := a.opts.Library.(quarantineSource)
	if !ok {
		apiError(w, 503, "library_unavailable")
		return
	}
	title, err := source.GiftTitle(r.Context(), gift)
	if err != nil {
		quarantineError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	replyJSON(w, 200, QuarantineTitle{Title: title})
}

// heldCards reveals the embargoed cards to the card scanner, which needs their covers to
// recognise the printed cards. Like the title reveal it is a protected POST and is
// never cached; the Library itself keeps to the masked list.
func (a *accountHandlers) heldCards(w http.ResponseWriter, r *http.Request) {
	var empty struct{}
	if !readJSON(w, r, &empty) || !a.libraryAccess(w, r) {
		return
	}
	source, ok := a.opts.Library.(quarantineSource)
	if !ok {
		apiError(w, 503, "library_unavailable")
		return
	}
	cards, err := source.HeldCards(r.Context())
	if err != nil {
		quarantineError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	replyJSON(w, 200, QuarantinedCards{Cards: a.photoCovers(r.Context(), cards)})
}

func validGift(gift library.GiftRef) bool {
	return yoto.ValidCardID(gift.ID) && gift.FirstSeen >= 0
}

func quarantineError(w http.ResponseWriter, err error) {
	if errors.Is(err, library.ErrCardMissing) || errors.Is(err, library.ErrAccountChanged) {
		apiError(w, 409, "quarantine_changed")
		return
	}
	apiError(w, 503, "library_unavailable")
}
