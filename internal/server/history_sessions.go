package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/library"
)

type historyPlaySendSource interface {
	HistoryPlaySends(context.Context, history.Filter) ([]history.PlaySend, error)
}

func (a *accountHandlers) activityFilter(r *http.Request) (history.Filter, bool) {
	f, ok := historyFilter(r, a.opts.Now())
	if !ok {
		return f, false
	}
	first, last := r.URL.Query().Get("first_day"), r.URL.Query().Get("last_day")
	if first == "" && last == "" {
		return f, true
	}
	zone := a.activityLocation()
	start, e1 := time.ParseInLocation(time.DateOnly, first, zone)
	end, e2 := time.ParseInLocation(time.DateOnly, last, zone)
	if e1 != nil || e2 != nil || end.Before(start) || start.UnixMilli() < 0 {
		return f, false
	}
	f.From, f.To = start.UnixMilli(), end.AddDate(0, 0, 1).UnixMilli()
	return f, f.To > f.From && f.To <= 253402300799999
}

func (a *accountHandlers) historySessions(w http.ResponseWriter, r *http.Request) {
	f, ok := a.activityFilter(r)
	if !ok || f.CursorID != "" || f.To-f.From > 3661*24*time.Hour.Milliseconds() {
		apiError(w, 400, "invalid_history_filter")
		return
	}
	source, ok := a.opts.History.(HistoryReportSource)
	if !ok {
		apiError(w, 503, "history_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	scan := sessionLookback(f)
	scan.Search = ""
	entries, err := source.HistoryReport(ctx, scan)
	if err != nil {
		historyReadError(w, err)
		return
	}
	a.markStreams(ctx, entries)
	zone := a.activityLocation()
	sessions := history.DailySessions(entries, f, zone)
	a.decorateSessions(ctx, sessions)
	replyCompressedJSON(w, r, 200, history.ActivityDays{Sessions: sessions, Timezone: zone.String()})
}

// markStreams identifies stream tracks in listening history for the Advanced battery log
// and for grouping Simple Activity rows between keep-alive reports.
func (a *accountHandlers) markStreams(ctx context.Context, entries []history.Entry) {
	index, ok := a.opts.Library.(streamIndex)
	if !ok || len(entries) == 0 {
		return
	}
	tracks, err := index.StreamTracks(ctx)
	if err != nil || len(tracks) == 0 {
		return
	}
	streams := make(map[library.StreamRef]bool, len(tracks))
	for _, track := range tracks {
		streams[track] = true
	}
	for i := range entries {
		entries[i].Stream = streams[library.StreamRef{Card: entries[i].CardID, Chapter: entries[i].ChapterKey, Track: entries[i].TrackKey}]
	}
}

// decorateSessions adds covers, icons and labels to every row, as the Advanced list has them,
// with one library lookup for the whole reply.
func (a *accountHandlers) decorateSessions(ctx context.Context, sessions []history.DailySession) {
	var flat []history.Entry
	for _, row := range sessions {
		flat = append(flat, row.Session.Entries...)
	}
	a.decorateHistory(ctx, flat)
	for i := range sessions {
		sessions[i].Session.Source = history.PlaybackController(sessions[i].Session.Source)
		entries := make([]history.Entry, len(sessions[i].Session.Entries))
		copy(entries, flat[:len(entries)])
		flat = flat[len(entries):]
		sessions[i].Session.Entries = entries
	}
}

func sessionLookback(f history.Filter) history.Filter {
	f.From = max(0, f.From-history.SessionGap.Milliseconds())
	return f
}

func historyReadError(w http.ResponseWriter, err error) {
	if errors.Is(err, history.ErrReportTooLarge) {
		apiError(w, 413, "history_report_too_large")
		return
	}
	apiError(w, 503, "history_unavailable")
}

func (a *accountHandlers) activityLocation() *time.Location {
	zone := a.householdLocation()
	if zone == time.Local {
		return time.UTC
	}
	return zone
}
