package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/shortcuts"
)

type BookmarkPlayRequest struct {
	PlayerID        string `json:"player_id"`
	ControlRevision string `json:"control_revision"`
	DetailRevision  string `json:"detail_revision"`
	PointID         string `json:"point_id"`
	ObservedAt      int64  `json:"observed_at"`
	StartOver       bool   `json:"start_over"`
	Shortcut        bool   `json:"shortcut"`
}

func (a *accountHandlers) playBookmark(w http.ResponseWriter, r *http.Request) {
	var input BookmarkPlayRequest
	if !readJSON(w, r, &input) || !a.bookmarkAccess(w, r) {
		return
	}
	if !validBookmarkPlay(input) {
		apiError(w, 400, "invalid_bookmark_play")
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
	point, err := a.bookmarkTarget(ctx, r.PathValue("id"), input)
	if err != nil {
		bookmarkError(w, err)
		return
	}
	detail, err := a.opts.Inspector.Detail(ctx, r.PathValue("id"))
	if err != nil {
		cardDetailError(w, err)
		return
	}
	if detail.Revision != input.DetailRevision {
		apiError(w, 409, "card_details_changed")
		return
	}
	selection, err := bookmarks.Selection(detail, point)
	if err != nil {
		bookmarkError(w, err)
		return
	}
	if err := a.opts.Inspector.ValidateSelection(ctx, selection); err != nil {
		cardDetailError(w, err)
		return
	}
	request := actor.ControlRequest{Action: "card_start", Revision: input.ControlRevision, Start: &selection}
	err = a.opts.Commands.Command(ctx, input.PlayerID, request)
	a.parentCommand(ctx, input.PlayerID, request.Action, err)
	if err != nil {
		commandError(w, err)
		return
	}
	replyJSON(w, 202, PlayerCommandReceipt{Status: "sent"})
}

func validBookmarkPlay(input BookmarkPlayRequest) bool {
	if input.PlayerID == "" || len(input.PlayerID) > 128 || len(input.ControlRevision) != 64 || len(input.DetailRevision) != 64 {
		return false
	}
	if input.StartOver {
		return input.PointID == "" && input.ObservedAt == 0
	}
	return input.PointID != "" && len(input.PointID) <= 128 && input.ObservedAt > 0
}

func (a *accountHandlers) bookmarkTarget(ctx context.Context, id string, input BookmarkPlayRequest) (*bookmarks.Point, error) {
	if input.Shortcut {
		if a.opts.Shortcuts == nil {
			return nil, bookmarks.ErrUnavailable
		}
		allowed, err := a.opts.Shortcuts.ShortcutAvailable(ctx, shortcuts.Target{CardID: id, PlayerID: input.PlayerID})
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, bookmarks.ErrUnavailable
		}
	}
	view, err := a.opts.Bookmarks.Bookmark(ctx, id)
	if err != nil {
		return nil, err
	}
	if !view.Enabled {
		return nil, bookmarks.ErrUnavailable
	}
	if input.StartOver {
		return nil, nil
	}
	for _, point := range view.Points {
		if point.ID == input.PointID && point.ObservedAt == input.ObservedAt {
			return &point, nil
		}
	}
	return nil, bookmarks.ErrChanged
}
