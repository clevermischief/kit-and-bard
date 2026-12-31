package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

type PlayerCommander interface {
	Command(context.Context, string, actor.ControlRequest) error
}

type PlayerCommandRequest struct {
	Action   string              `json:"action"`
	Revision string              `json:"control_revision"`
	Seconds  *int64              `json:"seconds,omitempty"`
	Color    *actor.LightColor   `json:"color,omitempty"`
	Start    *yoto.CardSelection `json:"start,omitempty"`
	// Level is the exact step for volume_set (0-16); the picker guards big jumps.
	Level *int64 `json:"level,omitempty"`
}

// A successful receipt means one broker handoff, never player confirmation.
type PlayerCommandReceipt struct {
	Status string `json:"status"`
}

func (a *accountHandlers) playerCommand(w http.ResponseWriter, r *http.Request) {
	var input PlayerCommandRequest
	if !readJSON(w, r, &input) {
		return
	}
	request := actor.ControlRequest{Action: input.Action, Revision: input.Revision, Seconds: input.Seconds, Color: input.Color, Start: input.Start, Level: input.Level}
	if input.Action == "card_navigate" || !actor.ValidControlRequest(request) || len(input.Revision) > 64 || (input.Action != "refresh" && len(input.Revision) != 64) {
		apiError(w, http.StatusBadRequest, "invalid_player_command")
		return
	}
	if a.opts.Commands == nil || a.opts.Players == nil {
		apiError(w, http.StatusServiceUnavailable, "player_controls_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status, err := a.opts.Vault.Inspect(ctx)
	if err != nil || (status != "ok" && status != "refreshing") {
		apiError(w, http.StatusConflict, "player_controls_unavailable")
		return
	}
	id := r.PathValue("id")
	if !visiblePlayer(a.opts.Players.Current(), id) {
		apiError(w, http.StatusNotFound, "player_not_available")
		return
	}
	err = a.opts.Commands.Command(ctx, id, request)
	a.parentCommand(ctx, id, request.Action, err)
	if err != nil {
		commandError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, PlayerCommandReceipt{Status: "sent"})
}

func visiblePlayer(fleet PlayerList, id string) bool {
	if fleet.Status != "ready" {
		return false
	}
	for _, player := range fleet.Players {
		if player.ID == id {
			return true
		}
	}
	return false
}

func commandError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, actor.ErrControlInvalid):
		apiError(w, http.StatusBadRequest, "invalid_player_command")
	case errors.Is(err, actor.ErrControlChanged):
		apiError(w, http.StatusConflict, "player_state_changed")
	case errors.Is(err, actor.ErrControlBusy):
		apiError(w, http.StatusConflict, "player_command_pending")
	case errors.Is(err, actor.ErrControlUnavailable):
		apiError(w, http.StatusConflict, "player_controls_unavailable")
	default:
		apiError(w, http.StatusServiceUnavailable, "player_command_unconfirmed")
	}
}
