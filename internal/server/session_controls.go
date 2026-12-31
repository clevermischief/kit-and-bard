package server

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"kitandbard/internal/commandlog"
	"kitandbard/internal/services"
	"kitandbard/internal/sessionwatch"
)

// SessionControls sends a person's command to the session a connected service is playing
// on a player. Only a command the session on the player's tile lists now is sent.
type SessionControls interface {
	Command(ctx context.Context, player string, in services.Command) (services.Speeds, error)
}

// SessionControlRequest is a skip's seconds or a speed; play, pause, previous and next
// carry neither.
type SessionControlRequest struct {
	Seconds *int     `json:"seconds,omitempty"`
	Rate    *float64 `json:"rate,omitempty"`
}

// SessionControlReceipt is the service's answer. Rate is the speed the player confirmed,
// for a change of speed; the new place shows on the tile once the service is read again.
type SessionControlReceipt struct {
	Status string   `json:"status"`
	Rate   *float64 `json:"rate,omitempty"`
}

// sessionControlTimeout bounds one command: a title the household browser plays answers
// once its own player has taken the command.
const sessionControlTimeout = 20 * time.Second

func (a *accountHandlers) sessionControl(w http.ResponseWriter, r *http.Request) {
	var input SessionControlRequest
	if !readJSON(w, r, &input) {
		return
	}
	command, ok := sessionCommand(r.PathValue("control"), input)
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_session_control")
		return
	}
	if a.opts.SessionControls == nil || a.opts.Players == nil {
		apiError(w, http.StatusServiceUnavailable, "session_controls_unavailable")
		return
	}
	id := r.PathValue("id")
	if !visiblePlayer(a.opts.Players.Current(), id) {
		apiError(w, http.StatusNotFound, "player_not_available")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), sessionControlTimeout)
	defer cancel()
	speeds, err := a.opts.SessionControls.Command(ctx, id, command)
	a.recordRefusal(ctx, id, "session_"+command.Name, sessionDetail(command), sessionResult(err))
	if err != nil {
		sessionControlError(w, err)
		return
	}
	receipt := SessionControlReceipt{Status: "done"}
	if command.Name == services.ControlRate {
		receipt.Rate = &speeds.Rate
	}
	replyJSON(w, http.StatusOK, receipt)
}

// sessionCommand is the command a request asks for, when it is one the contract takes:
// each carries only what it needs.
func sessionCommand(name string, in SessionControlRequest) (services.Command, bool) {
	command := services.Command{Name: name}
	switch name {
	case services.ControlPlay, services.ControlPause, services.ControlPrevious, services.ControlNext:
		return command, in.Seconds == nil && in.Rate == nil
	case services.ControlSkip:
		if in.Seconds == nil || in.Rate != nil || (*in.Seconds != services.SkipSeconds && *in.Seconds != -services.SkipSeconds) {
			return command, false
		}
		command.Seconds = *in.Seconds
		return command, true
	case services.ControlRate:
		if in.Rate == nil || in.Seconds != nil || !(*in.Rate > 0 && *in.Rate <= 8) || math.IsNaN(*in.Rate) {
			return command, false
		}
		command.Rate = *in.Rate
		return command, true
	}
	return command, false
}

func sessionDetail(command services.Command) commandlog.CommandDetail {
	detail := commandlog.CommandDetail{}
	if command.Name == services.ControlSkip {
		seconds := int64(command.Seconds)
		detail.Seconds = &seconds
	}
	if command.Name == services.ControlRate {
		rate := command.Rate
		detail.Rate = &rate
	}
	return detail
}

// sessionResult is how the command log names what came of a command.
func sessionResult(err error) string {
	var failure services.Failure
	switch {
	case err == nil:
		return "sent"
	case errors.Is(err, sessionwatch.ErrNotOffered):
		return services.FailNotOffered
	case errors.As(err, &failure):
		return failure.Code
	}
	return "failed"
}

func sessionControlError(w http.ResponseWriter, err error) {
	var failure services.Failure
	errors.As(err, &failure)
	switch {
	case errors.Is(err, sessionwatch.ErrNotOffered), failure.Code == services.FailNotOffered, failure.Code == services.FailNotFound:
		apiError(w, http.StatusConflict, "session_control_not_offered")
	case failure.Code == services.FailUnsupported:
		apiError(w, http.StatusUnprocessableEntity, "session_control_unsupported")
	case failure.Code == services.FailGrant || failure.Code == services.FailKey:
		apiError(w, http.StatusConflict, "session_controls_not_allowed")
	case errors.Is(err, services.ErrInvalid), failure.Code == services.FailRefused:
		apiError(w, http.StatusBadRequest, "invalid_session_control")
	default:
		apiError(w, http.StatusServiceUnavailable, "session_control_unavailable")
	}
}
