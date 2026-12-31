package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

type CardInspector interface {
	Detail(context.Context, string) (yoto.CardDetail, error)
	ValidateSelection(context.Context, yoto.CardSelection) error
	AllowStart(yoto.CardSelection) bool
}

type CardPlayRequest struct {
	PlayerID        string `json:"player_id"`
	ControlRevision string `json:"control_revision"`
	DetailRevision  string `json:"detail_revision"`
	ChapterKey      string `json:"chapter_key"`
	TrackKey        string `json:"track_key"`
}

func (a *accountHandlers) cardDetail(w http.ResponseWriter, r *http.Request) {
	if !a.libraryAccess(w, r) {
		return
	}
	if a.opts.Inspector == nil {
		apiError(w, 503, "card_unavailable")
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, 503, "card_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	detail, err := a.opts.Inspector.Detail(ctx, r.PathValue("id"))
	if err != nil {
		cardDetailError(w, err)
		return
	}
	if !a.libraryAccess(w, r) {
		return
	}
	if source, ok := a.opts.Library.(libraryPresentation); ok {
		detail = source.PresentDetail(detail)
	}
	detail.Card = a.photoCovers(ctx, []yoto.LibraryCard{detail.Card})[0]
	replyJSON(w, http.StatusOK, detail)
}

func (a *accountHandlers) playLibraryCard(w http.ResponseWriter, r *http.Request) {
	var input CardPlayRequest
	if !readJSON(w, r, &input) || !a.libraryAccess(w, r) {
		return
	}
	a.startLibraryCard(w, r, input, r.PathValue("id"))
}

func (a *accountHandlers) startLibraryCard(w http.ResponseWriter, r *http.Request, input CardPlayRequest, cardID string) {
	selection := yoto.CardSelection{CardID: cardID, ChapterKey: input.ChapterKey, TrackKey: input.TrackKey, Revision: input.DetailRevision}
	command := actor.ControlRequest{Action: "card_start", Revision: input.ControlRevision, Start: &selection}
	if len(input.PlayerID) > 128 || len(input.ControlRevision) != 64 || !actor.ValidControlRequest(command) {
		apiError(w, 400, "invalid_card_selection")
		return
	}
	if a.opts.Inspector == nil || a.opts.Commands == nil || a.opts.Players == nil {
		apiError(w, 503, "card_unavailable")
		return
	}
	if !visiblePlayer(a.opts.Players.Current(), input.PlayerID) {
		apiError(w, 404, "player_not_available")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.opts.Inspector.ValidateSelection(ctx, selection); err != nil {
		cardDetailError(w, err)
		return
	}
	err := a.opts.Commands.Command(ctx, input.PlayerID, command)
	a.parentCommand(ctx, input.PlayerID, command.Action, err)
	if err != nil {
		commandError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, PlayerCommandReceipt{Status: "sent"})
}

func cardDetailError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, library.ErrCardMissing):
		apiError(w, 404, "card_not_available")
	case errors.Is(err, library.ErrSelectionChanged), errors.Is(err, library.ErrAccountChanged):
		apiError(w, 409, "card_details_changed")
	default:
		apiError(w, 503, "card_unavailable")
	}
}
