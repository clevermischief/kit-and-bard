package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"kitandbard/internal/apikey"
	"kitandbard/internal/commandlog"
)

// Herald's routes beyond the jukebox page's: battery, routines and Pause all. Each one
// checks the key's scope and then hands the request to the dashboard's own handler, so the
// rules stay in one place.

// heraldBattery answers the dashboard's battery report for one of the key's players.
func (a *accountHandlers) heraldBattery(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	if !j.HasPlayer(r.PathValue("id")) {
		apiError(w, http.StatusNotFound, "player_not_allowed")
		return
	}
	a.batteryReport(w, r)
}

// heraldRoutinesToday is one of the key's players' routines today: ?player= is required.
func (a *accountHandlers) heraldRoutinesToday(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	player := r.URL.Query().Get("player")
	if player == "" || !j.HasPlayer(player) {
		apiError(w, http.StatusNotFound, "player_not_allowed")
		return
	}
	a.routinesToday(w, r)
}

// heraldRoutineRun runs or skips a routine on one of the key's players. The routine's own
// commands go in the command log under its name; this line records the key that asked.
func (a *accountHandlers) heraldRoutineRun(skip bool) keyHandler {
	return func(w http.ResponseWriter, r *http.Request, j apikey.Key) {
		raw, err := io.ReadAll(r.Body)
		var input RoutineSlotRequest
		if err != nil || json.Unmarshal(raw, &input) != nil {
			apiError(w, http.StatusBadRequest, "invalid_json")
			return
		}
		action := "routine_run"
		if skip {
			action = "routine_skip"
		}
		if code, status := a.routineAdmits(j, input.PlayerID); code != "" {
			apiError(w, status, code)
			a.recordRefusal(r.Context(), input.PlayerID, action, commandlog.CommandDetail{}, code)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		answer := &capturedAnswer{header: http.Header{}, status: http.StatusOK}
		if skip {
			a.skipRoutineSlot(answer, r)
		} else {
			a.runRoutine(answer, r)
		}
		result := "sent"
		if answer.status >= 300 {
			result = "failed"
		}
		a.recordRefusal(r.Context(), input.PlayerID, action, commandlog.CommandDetail{}, result)
		answer.replay(w)
	}
}

// routineAdmits checks the key's switches and that the player is the key's.
func (a *accountHandlers) routineAdmits(j apikey.Key, player string) (string, int) {
	if code, status := a.keyAdmits(j); code != "" {
		return code, status
	}
	if !j.HasPlayer(player) {
		return "player_not_allowed", http.StatusNotFound
	}
	return "", 0
}

// heraldPauseAll pauses every one of the key's players that is playing, at its current state.
func (a *accountHandlers) heraldPauseAll(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	var input struct{}
	if !readJSON(w, r, &input) {
		return
	}
	if code, status := a.keyAdmits(j); code != "" {
		apiError(w, status, code)
		return
	}
	if a.opts.Commands == nil || a.opts.Players == nil {
		apiError(w, http.StatusServiceUnavailable, "player_controls_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	targets := []PlayerPauseTarget{}
	for _, p := range a.opts.Players.Current().Players {
		if j.HasPlayer(p.ID) && pauseEligible(p) {
			targets = append(targets, PlayerPauseTarget{ID: p.ID, Revision: p.ControlRevision})
		}
	}
	batch := pauseBatch{handlers: a, targets: targets, results: make([]PlayerPauseResult, len(targets))}
	for i, target := range targets {
		batch.results[i] = PlayerPauseResult{ID: target.ID, Status: "not_sent"}
	}
	batch.run(ctx)
	if !j.IsJukebox() { // a home service's command is a parent's
		for _, target := range targets {
			a.parentCommand(ctx, target.ID, "pause_all", nil)
		}
	}
	replyJSON(w, http.StatusOK, PlayerPauseResponse{Players: batch.results})
}

// keyAdmits checks a key's Pause now, schedule and command limit, as for a control.
func (a *accountHandlers) keyAdmits(j apikey.Key) (string, int) {
	switch {
	case j.Paused:
		return "key_paused", http.StatusConflict
	case !j.Open(a.opts.Now(), a.householdLocation()):
		return "key_closed", http.StatusConflict
	case !a.keyLimits.commandAllowed(j.ID, a.opts.Now()):
		return "rate_limited", http.StatusTooManyRequests
	}
	return "", 0
}
