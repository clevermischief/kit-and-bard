package server

import (
	"context"
	"net/http"
	"time"

	"kitandbard/internal/storage"
)

func (a *accountHandlers) previewDeleteData(w http.ResponseWriter, r *http.Request) {
	if a.opts.DataPrivacy.Store == nil {
		apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
		return
	}
	var req DataDeletePreviewRequest
	if !readJSON(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	preview, code := a.buildDeletePreview(ctx, req)
	if code != "" {
		apiError(w, statusForDeleteCode(code), code)
		return
	}
	token, ok := a.issueDataToken("delete", preview.Kind, preview.PlayerID)
	if !ok {
		apiError(w, http.StatusTooManyRequests, "confirmation_busy")
		return
	}
	preview.Token = token
	replyJSON(w, http.StatusOK, preview)
}

func (a *accountHandlers) buildDeletePreview(ctx context.Context, req DataDeletePreviewRequest) (DataDeletePreview, string) {
	switch req.Kind {
	case "artwork":
		if req.PlayerID != "" {
			return DataDeletePreview{}, "invalid_delete_target"
		}
		if a.opts.Artwork == nil || a.opts.DataPrivacy.ClearArtwork == nil {
			return DataDeletePreview{}, "data_privacy_unavailable"
		}
		art := a.opts.Artwork.Status()
		return DataDeletePreview{Kind: "artwork", Count: int64(art.Ready), Bytes: art.Bytes}, ""
	case "history", "battery":
		if !a.opts.Modules.Players() {
			return DataDeletePreview{}, "invalid_delete_target"
		}
		counts, err := a.opts.DataPrivacy.Store.PrivacySummary(ctx)
		if err != nil {
			return DataDeletePreview{}, "data_privacy_unavailable"
		}
		return deleteCountsForScope(req.Kind, req.PlayerID, counts)
	default:
		return DataDeletePreview{}, "invalid_delete_target"
	}
}

func deleteCountsForScope(kind, playerID string, counts storage.PrivacyCounts) (DataDeletePreview, string) {
	if playerID == "" {
		if kind == "history" {
			return DataDeletePreview{Kind: kind, Count: counts.HistoryCount, OldestAt: counts.HistoryOldest}, ""
		}
		return DataDeletePreview{Kind: kind, Count: counts.BatteryCount, OldestAt: counts.BatteryOldest}, ""
	}
	for _, p := range counts.Players {
		if p.ID != playerID {
			continue
		}
		if kind == "history" {
			return DataDeletePreview{Kind: kind, PlayerID: p.ID, PlayerName: p.Name, Count: p.HistoryCount, OldestAt: p.HistoryOldest}, ""
		}
		return DataDeletePreview{Kind: kind, PlayerID: p.ID, PlayerName: p.Name, Count: p.BatteryCount, OldestAt: p.BatteryOldest}, ""
	}
	return DataDeletePreview{}, "player_not_found"
}

func statusForDeleteCode(code string) int {
	switch code {
	case "player_not_found":
		return http.StatusNotFound
	case "invalid_delete_target":
		return http.StatusBadRequest
	default:
		return http.StatusServiceUnavailable
	}
}

func (a *accountHandlers) applyDeleteData(w http.ResponseWriter, r *http.Request) {
	if a.opts.DataPrivacy.Store == nil {
		apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
		return
	}
	var req DataDeleteRequest
	if !readJSON(w, r, &req) {
		return
	}
	token, ok := a.consumeDataToken(req.Token, "delete")
	if !ok {
		apiError(w, http.StatusConflict, "invalid_confirmation_token")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var deleted, freed int64
	var err error
	switch token.kind {
	case "history":
		remove := a.opts.DataPrivacy.Store.DeleteHistory
		if a.opts.PlayerSettings != nil {
			deleted, err = a.opts.PlayerSettings.DeleteHistory(ctx, token.playerID, remove)
		} else {
			deleted, err = remove(ctx, token.playerID)
		}
	case "battery":
		deleted, err = a.opts.DataPrivacy.Store.DeleteBattery(ctx, token.playerID)
	case "artwork":
		if a.opts.DataPrivacy.ClearArtwork == nil {
			apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
			return
		}
		var files int
		files, freed, err = a.opts.DataPrivacy.ClearArtwork(ctx)
		deleted = int64(files)
	default:
		apiError(w, http.StatusBadRequest, "invalid_delete_target")
		return
	}
	if err != nil {
		a.logger.WarnContext(ctx, "selective delete failed", "kind", token.kind, "err", err)
		apiError(w, http.StatusServiceUnavailable, "delete_failed")
		return
	}
	replyJSON(w, http.StatusOK, DataDeleteResult{OK: true, Kind: token.kind, PlayerID: token.playerID, Deleted: deleted, Bytes: freed})
}

func (a *accountHandlers) previewForgetPlayer(w http.ResponseWriter, r *http.Request) {
	if a.opts.DataPrivacy.Store == nil || !a.opts.Modules.Players() {
		apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
		return
	}
	var req ForgetPlayerPreviewRequest
	if !readJSON(w, r, &req) {
		return
	}
	if req.PlayerID == "" {
		apiError(w, http.StatusBadRequest, "invalid_player")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	report, found, err := a.opts.DataPrivacy.Store.PreviewForgetPlayer(ctx, req.PlayerID)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
		return
	}
	if !found {
		apiError(w, http.StatusNotFound, "player_not_found")
		return
	}
	snaps := 0
	if a.opts.DataPrivacy.CountSnapshots != nil {
		if n, err := a.opts.DataPrivacy.CountSnapshots(ctx, req.PlayerID); err == nil {
			snaps = n
		}
	}
	token, ok := a.issueDataToken("forget", "player", req.PlayerID)
	if !ok {
		apiError(w, http.StatusTooManyRequests, "confirmation_busy")
		return
	}
	replyJSON(w, http.StatusOK, ForgetPlayerPreview{
		PlayerID:      report.PlayerID,
		Name:          report.Name,
		Model:         report.Model,
		HistoryCount:  report.HistoryCount,
		BatteryCount:  report.BatteryCount,
		BookmarkCount: report.BookmarkCount,
		SnapshotCount: snaps,
		ListenerLinks: report.ListenerLinks,
		RoutineLinks:  report.RoutineLinks,
		APIKeyLinks:   report.APIKeyLinks,
		Token:         token,
	})
}

func (a *accountHandlers) applyForgetPlayer(w http.ResponseWriter, r *http.Request) {
	if a.opts.DataPrivacy.Store == nil || !a.opts.Modules.Players() {
		apiError(w, http.StatusServiceUnavailable, "data_privacy_unavailable")
		return
	}
	var req ForgetPlayerRequest
	if !readJSON(w, r, &req) {
		return
	}
	token, ok := a.consumeDataToken(req.Token, "forget")
	if !ok {
		apiError(w, http.StatusConflict, "invalid_confirmation_token")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	report, found, err := a.opts.DataPrivacy.Store.ForgetPlayer(ctx, token.playerID)
	if err != nil {
		a.logger.WarnContext(ctx, "forget player failed", "err", err)
		apiError(w, http.StatusServiceUnavailable, "forget_failed")
		return
	}
	if !found {
		apiError(w, http.StatusNotFound, "player_not_found")
		return
	}
	removedSnaps := 0
	if a.opts.DataPrivacy.ForgetSnapshots != nil {
		if n, snapErr := a.opts.DataPrivacy.ForgetSnapshots(ctx, token.playerID); snapErr != nil {
			a.logger.WarnContext(ctx, "forget player snapshots failed", "err", snapErr)
		} else {
			removedSnaps = n
		}
	}
	replyJSON(w, http.StatusOK, ForgetPlayerResult{OK: true, PlayerID: report.PlayerID, Name: report.Name, RemovedSnapshots: removedSnaps})
}

func (a *accountHandlers) resetData(w http.ResponseWriter, r *http.Request) {
	if a.opts.DataPrivacy.StageReset == nil {
		apiError(w, http.StatusServiceUnavailable, "reset_unavailable")
		return
	}
	var req ResetDataRequest
	if !readJSON(w, r, &req) {
		return
	}
	if req.Phrase != storage.ResetConfirmPhrase {
		apiError(w, http.StatusBadRequest, "invalid_reset_phrase")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if check := a.opts.DataPrivacy.CheckReset; check != nil && check(ctx) != nil {
		apiError(w, http.StatusConflict, "reset_unavailable")
		return
	}
	for _, app := range []string{"players", "studio"} {
		if err := a.disconnectGrant(ctx, app); err != nil {
			a.logger.WarnContext(ctx, "reset disconnect failed", "app", app, "err", err)
			apiError(w, http.StatusServiceUnavailable, "reset_unavailable")
			return
		}
	}
	if err := a.opts.DataPrivacy.StageReset(ctx, a.opts.Now()); err != nil {
		a.logger.WarnContext(ctx, "reset staging failed", "err", err)
		apiError(w, http.StatusServiceUnavailable, "reset_unavailable")
		return
	}
	restarting := a.opts.DataPrivacy.RequestShutdown != nil
	replyJSON(w, http.StatusOK, ResetDataResult{OK: true, Restarting: restarting})
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	if restarting {
		time.AfterFunc(150*time.Millisecond, a.opts.DataPrivacy.RequestShutdown)
	}
}
