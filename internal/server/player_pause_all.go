package server

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"kitandbard/internal/actor"
)

type PlayerPauseTarget struct {
	ID       string `json:"id"`
	Revision string `json:"control_revision"`
}

type PlayerPauseRequest struct {
	Players []PlayerPauseTarget `json:"players"`
}

type PlayerPauseResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type PlayerPauseResponse struct {
	Players []PlayerPauseResult `json:"players"`
}

func validPauseTargets(targets []PlayerPauseTarget) bool {
	if len(targets) == 0 || len(targets) > 100 {
		return false
	}
	seen := make(map[string]bool, len(targets))
	for _, target := range targets {
		if target.ID == "" || len(target.ID) > 512 || seen[target.ID] {
			return false
		}
		seen[target.ID] = true
		if target.Revision != "" {
			if len(target.Revision) != 64 {
				return false
			}
			if _, err := hex.DecodeString(target.Revision); err != nil {
				return false
			}
		}
	}
	return true
}

func (a *accountHandlers) pauseAllPlayers(w http.ResponseWriter, r *http.Request) {
	var input PlayerPauseRequest
	if !readJSON(w, r, &input) {
		return
	}
	if !validPauseTargets(input.Players) {
		apiError(w, http.StatusBadRequest, "invalid_pause_targets")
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
	batch := pauseBatch{handlers: a, targets: input.Players, results: make([]PlayerPauseResult, len(input.Players))}
	for i, target := range input.Players {
		batch.results[i] = PlayerPauseResult{ID: target.ID, Status: "not_sent"}
	}
	batch.run(ctx)
	// Pause all ends routines on every player it was aimed at, paused or not.
	for _, target := range input.Players {
		a.parentCommand(ctx, target.ID, "pause_all", nil)
	}
	replyJSON(w, http.StatusOK, PlayerPauseResponse{Players: batch.results})
}

// A request owns and joins at most four workers, with one shared deadline.
// Each slot is written by exactly one worker and read only after the join.
type pauseBatch struct {
	handlers *accountHandlers
	targets  []PlayerPauseTarget
	results  []PlayerPauseResult
	workers  sync.WaitGroup
}

func (b *pauseBatch) run(ctx context.Context) {
	for offset := range min(4, len(b.targets)) {
		b.workers.Add(1)
		go b.worker(ctx, offset)
	}
	b.workers.Wait()
}

func (b *pauseBatch) worker(ctx context.Context, offset int) {
	defer b.workers.Done()
	defer func() {
		if recover() != nil {
			b.handlers.logger.ErrorContext(ctx, "pause batch worker panic", "stack", string(debug.Stack()))
		}
	}()
	for i := offset; i < len(b.targets); i += 4 {
		if ctx.Err() != nil {
			return
		}
		b.results[i].Status = "unconfirmed"
		b.results[i].Status = b.handlers.pauseOne(ctx, b.targets[i])
	}
}

func pauseEligible(player PlayerView) bool {
	return player.Connection == "online" && player.PlaybackControllable && player.ControlRevision != "" &&
		(player.CardPresence == "physical" || player.CardPresence == "remote") &&
		(player.Playback == "playing" || player.Playback == "unknown")
}

func (a *accountHandlers) pauseOne(ctx context.Context, target PlayerPauseTarget) string {
	fleet := a.opts.Players.Current()
	if fleet.Status != "ready" {
		return "unavailable"
	}
	for _, player := range fleet.Players {
		if player.ID != target.ID {
			continue
		}
		if !pauseEligible(player) {
			return "skipped"
		}
		if player.ControlRevision != target.Revision {
			return "changed"
		}
		if ctx.Err() != nil {
			return "not_sent"
		}
		err := a.opts.Commands.Command(ctx, target.ID, actor.ControlRequest{Action: "pause", Revision: target.Revision})
		return pauseCommandStatus(err)
	}
	return "unavailable"
}

func pauseCommandStatus(err error) string {
	switch {
	case err == nil:
		return "sent"
	case errors.Is(err, actor.ErrControlChanged), errors.Is(err, actor.ErrControlBusy):
		return "changed"
	case errors.Is(err, actor.ErrControlUnavailable):
		return "unavailable"
	default:
		return "unconfirmed"
	}
}
