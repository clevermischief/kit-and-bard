package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"kitandbard/internal/commandlog"
)

// CommandLogPage is a page of the command log, newest first. Before pages back.
type CommandLogPage struct {
	Entries []commandlog.CommandEntry `json:"entries"`
	Before  int64                     `json:"before"`
}

func (a *accountHandlers) mountCommandLog(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/commands", a.require(true, http.HandlerFunc(a.commandLog)))
}

// commandLog answers a page, filtered by player, source kind and source ID (a key).
func (a *accountHandlers) commandLog(w http.ResponseWriter, r *http.Request) {
	if a.opts.CommandLog == nil {
		apiError(w, http.StatusServiceUnavailable, "command_log_unavailable")
		return
	}
	q := r.URL.Query()
	f := commandlog.Filter{PlayerID: q.Get("player"), Kind: q.Get("kind")}
	var err error
	for name, target := range map[string]*int64{"source": &f.SourceID, "before": &f.Before} {
		if raw := q.Get(name); raw != "" {
			if *target, err = strconv.ParseInt(raw, 10, 64); err != nil || *target < 0 {
				apiError(w, http.StatusBadRequest, "invalid_command_filter")
				return
			}
		}
	}
	if len(f.PlayerID) > 128 || len(f.Kind) > 16 {
		apiError(w, http.StatusBadRequest, "invalid_command_filter")
		return
	}
	entries, err := a.opts.CommandLog.Page(r.Context(), f)
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "command_log_unavailable")
		return
	}
	page := CommandLogPage{Entries: entries}
	if len(entries) == commandlog.PageSize {
		page.Before = entries[len(entries)-1].ID
	}
	replyJSON(w, http.StatusOK, page)
}

// recordRefusal logs a command Kit & Bard did not pass through the player command path:
// one a key asked for and was refused, or a settings write.
func (a *accountHandlers) recordRefusal(ctx context.Context, player, action string, detail commandlog.CommandDetail, code string) {
	if a.opts.CommandLog != nil && a.opts.CommandLog.Record(ctx, player, action, detail, code) != nil {
		a.logger.WarnContext(ctx, "command not logged")
	}
}

// viaFor names the dashboard route a command came through, as a stable code the web app
// puts into words.
func viaFor(pattern string) string {
	_, path, _ := strings.Cut(pattern, " ")
	switch {
	case strings.HasSuffix(path, "/players/{id}/commands"), strings.HasSuffix(path, "/players/{id}/session/{control}"):
		return "player_controls"
	case strings.HasSuffix(path, "/players/{id}/navigate"):
		return "player_navigation"
	case strings.HasSuffix(path, "/players/pause-all"):
		return "pause_all"
	case strings.Contains(path, "/shortcuts/"):
		return "shortcut"
	case strings.HasSuffix(path, "/bookmark/play"):
		return "bookmark"
	case strings.HasPrefix(path, "/api/v1/cards/"):
		return "library"
	case strings.Contains(path, "/hardware"), strings.Contains(path, "/alarms/"):
		return "player_settings"
	case strings.HasPrefix(path, "/api/v1/routines"):
		return "routines"
	case strings.HasPrefix(path, "/api/v1/builder"):
		return "studio"
	}
	return "dashboard"
}

// recordSetting logs a write of a player's settings, which goes to Yoto rather than through
// the player command path.
func (a *accountHandlers) recordSetting(ctx context.Context, player, setting string, err error) {
	result := "sent"
	if err != nil {
		result = "failed"
	}
	a.recordRefusal(ctx, player, "settings", commandlog.CommandDetail{Setting: setting}, result)
}
