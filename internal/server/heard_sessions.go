package server

import (
	"context"
	"net/http"
	"slices"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
)

// HeardSession is one playback with the entry IDs needed to correct its listeners.
type HeardSession struct {
	First    history.Entry `json:"first"`
	Entries  []string      `json:"entries"`
	Start    int64         `json:"start"`
	End      int64         `json:"end"`
	Day      string        `json:"day"`
	Editable bool          `json:"editable"`
}

// HeardSessionsView carries household calendar labels and previously saved answers.
type HeardSessionsView struct {
	Range     string            `json:"range"`
	Timezone  string            `json:"timezone"`
	Today     string            `json:"today"`
	Yesterday string            `json:"yesterday"`
	Sessions  []HeardSession    `json:"sessions"`
	Entries   []listeners.Heard `json:"entries"`
}

func heardDays(choice string, now time.Time) (string, history.Filter, bool) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if choice == "auto" {
		choice = "today"
		if now.Hour() < 12 {
			choice = "yesterday"
		}
	}
	first, last := today, today.AddDate(0, 0, 1)
	switch choice {
	case "today":
	case "yesterday":
		first, last = today.AddDate(0, 0, -1), today
	case "week":
		first = today.AddDate(0, 0, -6)
	default:
		return choice, history.Filter{}, false
	}
	return choice, history.Filter{From: first.UnixMilli(), To: last.UnixMilli()}, true
}

func (a *accountHandlers) heardSessions(w http.ResponseWriter, r *http.Request) {
	loc := a.activityLocation()
	now := a.opts.Now().In(loc)
	choice, f, ok := heardDays(r.URL.Query().Get("range"), now)
	if !ok {
		apiError(w, 400, "invalid_range")
		return
	}
	source, ok := a.opts.History.(HistoryReportSource)
	if !ok || a.opts.Heard == nil {
		apiError(w, 503, "history_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	// Include neighbouring plays and corrections across midnight. A session near an
	// edge of this bounded scan may have more entries, so leave it read-only.
	scan := history.Filter{From: max(0, f.From-(24*time.Hour).Milliseconds()), To: f.To + (24 * time.Hour).Milliseconds()}
	entries, err := source.HistoryReport(ctx, scan)
	if err != nil {
		historyReadError(w, err)
		return
	}
	rows := heardRows(entries, f, scan, loc)
	first := make([]history.Entry, len(rows))
	ids := make(map[string]bool)
	for i, row := range rows {
		first[i] = row.First
		for _, id := range row.Entries {
			ids[id] = true
		}
	}
	a.decorateHistory(ctx, first)
	for i := range rows {
		rows[i].First = first[i]
	}
	saved, err := a.opts.Heard.HeardBetween(ctx, time.UnixMilli(scan.From), time.UnixMilli(scan.To))
	if err != nil {
		heardError(w, err)
		return
	}
	answers := make([]listeners.Heard, 0)
	for _, answer := range saved {
		if ids[answer.EntryID] {
			answers = append(answers, answer)
		}
	}
	replyCompressedJSON(w, r, 200, HeardSessionsView{Range: choice, Timezone: loc.String(), Today: now.Format(time.DateOnly), Yesterday: now.AddDate(0, 0, -1).Format(time.DateOnly), Sessions: rows, Entries: answers})
}

func heardRows(entries []history.Entry, f, scan history.Filter, loc *time.Location) []HeardSession {
	rows := make([]HeardSession, 0)
	gap := history.SessionGap.Milliseconds()
	for _, s := range history.Sessions(entries) {
		if s.StartedAt >= f.To || s.EndedAt < f.From {
			continue
		}
		ids := make([]string, len(s.Entries))
		for i, e := range s.Entries {
			ids[i] = e.ID
		}
		start, end := max(s.StartedAt, f.From), min(s.EndedAt, f.To)
		complete := (scan.From == 0 || s.StartedAt-scan.From > gap) && scan.To-s.EndedAt > gap
		rows = append(rows, HeardSession{First: s.Entries[0], Entries: ids, Start: start, End: end, Day: time.UnixMilli(start).In(loc).Format(time.DateOnly), Editable: complete && len(ids) <= listeners.MaxHeardEntries})
	}
	slices.Reverse(rows)
	return rows
}
