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

type PlayerNavigationRequest struct {
	Action   string `json:"action"`
	Revision string `json:"control_revision"`
	Seconds  *int   `json:"seconds,omitempty"`
}

type PlayerNavigationReceipt struct {
	Status     string `json:"status"`
	CardID     string `json:"card_id"`
	ChapterKey string `json:"chapter_key"`
	TrackKey   string `json:"track_key"`
	Seconds    *int   `json:"seconds"`
}

func validNavigationInput(input PlayerNavigationRequest) bool {
	if len(input.Revision) != 64 {
		return false
	}
	if input.Action == "seek" {
		return input.Seconds != nil && *input.Seconds >= 0 && *input.Seconds <= 31536000
	}
	return (input.Action == "next" || input.Action == "previous" || input.Action == "restart") && input.Seconds == nil
}

func (a *accountHandlers) navigatePlayer(w http.ResponseWriter, r *http.Request) {
	var input PlayerNavigationRequest
	if !readJSON(w, r, &input) {
		return
	}
	if !validNavigationInput(input) {
		apiError(w, 400, "invalid_player_navigation")
		return
	}
	if a.opts.Inspector == nil || a.opts.Commands == nil || a.opts.Players == nil {
		apiError(w, 503, "player_controls_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	status, err := a.opts.Vault.Inspect(ctx)
	if err != nil || (status != "ok" && status != "refreshing") {
		apiError(w, 409, "player_controls_unavailable")
		return
	}
	before, ok := navigationPlayer(a.opts.Players.Current(), r.PathValue("id"), input.Revision)
	if !ok {
		apiError(w, 409, "player_state_changed")
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(a.opts.Now().Add(55 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		apiError(w, 503, "player_controls_unavailable")
		return
	}
	selection, err := a.prepareNavigation(ctx, before, input)
	if err != nil {
		navigationError(w, err)
		return
	}
	if _, ok := navigationPlayer(a.opts.Players.Current(), before.ID, input.Revision); !ok {
		apiError(w, 409, "player_state_changed")
		return
	}
	commandCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	request := actor.ControlRequest{Action: "card_navigate", Revision: input.Revision, Start: &selection}
	err = a.opts.Commands.Command(commandCtx, before.ID, request)
	a.parentCommand(commandCtx, before.ID, request.Action, err)
	if err != nil {
		commandError(w, err)
		return
	}
	replyJSON(w, 202, PlayerNavigationReceipt{Status: "sent", CardID: selection.CardID, ChapterKey: selection.ChapterKey, TrackKey: selection.TrackKey, Seconds: selection.SecondsIn})
}

func navigationError(w http.ResponseWriter, err error) {
	if errors.Is(err, library.ErrNavigationUnavailable) {
		apiError(w, 409, "chapter_or_position_unavailable")
		return
	}
	cardDetailError(w, err)
}

func (a *accountHandlers) prepareNavigation(ctx context.Context, before PlayerView, input PlayerNavigationRequest) (yoto.CardSelection, error) {
	detail, err := a.opts.Inspector.Detail(ctx, before.ActiveCardID)
	if err != nil {
		return yoto.CardSelection{}, err
	}
	if detail.Card.ID != before.ActiveCardID {
		return yoto.CardSelection{}, library.ErrSelectionChanged
	}
	selection, err := library.NavigationSelection(detail, library.NavigationInput{Action: input.Action, ChapterKey: before.ActiveChapterKey, TrackKey: before.ActiveTrackKey, Seconds: input.Seconds, Position: playingPosition(before, a.opts.Now())})
	if err != nil {
		return yoto.CardSelection{}, err
	}
	return selection, a.opts.Inspector.ValidateSelection(ctx, selection)
}

func navigationPlayer(fleet PlayerList, id, revision string) (PlayerView, bool) {
	if fleet.Status != "ready" {
		return PlayerView{}, false
	}
	for _, p := range fleet.Players {
		if p.ID == id {
			return p, p.Connection == "online" && p.PlaybackControllable && p.CardStartControllable && p.ControlRevision == revision &&
				yoto.ValidCardID(p.ActiveCardID) && p.ActiveChapterKey != "" && p.ActiveTrackKey != "" && (p.CardPresence == "physical" || p.CardPresence == "remote")
		}
	}
	return PlayerView{}, false
}

// playingPosition is how far into its track a player is now, in seconds: the last report,
// moved on by the time since while playing. Nil when unknown.
func playingPosition(p PlayerView, now time.Time) *int64 {
	if p.Position == nil {
		return nil
	}
	position := *p.Position
	if p.Playback == "playing" && p.PositionObservedAt > 0 {
		if elapsed := now.UnixMilli() - p.PositionObservedAt; elapsed > 0 {
			position += elapsed / 1000
		}
	}
	return &position
}
