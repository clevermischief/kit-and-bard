package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kitandbard/internal/history"
	"kitandbard/internal/library"
)

type HistorySource interface {
	History(context.Context, history.Filter) (history.Page, error)
}

func (a *accountHandlers) listeningHistory(w http.ResponseWriter, r *http.Request) {
	filter, ok := a.activityFilter(r)
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_history_filter")
		return
	}
	if a.opts.History == nil {
		apiError(w, http.StatusServiceUnavailable, "history_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	page, err := a.opts.History.History(ctx, filter)
	if errors.Is(err, history.ErrReportTooLarge) {
		apiError(w, http.StatusRequestEntityTooLarge, "history_report_too_large")
		return
	}
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "history_unavailable")
		return
	}
	a.markStreams(ctx, page.Entries)
	a.decorateHistory(ctx, page.Entries)
	replyJSON(w, http.StatusOK, page)
}

// playedArt is the library's cover, icon and label lookup for listened items.
type playedArt interface {
	PlayedArt(context.Context, []library.PlayedItem) []library.PlayedArt
}

// decorateHistory attributes each displayed play and adds its art from kept library data.
func (a *accountHandlers) decorateHistory(ctx context.Context, entries []history.Entry) {
	for i := range entries {
		entries[i].Source = history.PlaybackController(entries[i].Source)
	}
	source, ok := a.opts.Library.(playedArt)
	if !ok || len(entries) == 0 {
		return
	}
	items := make([]library.PlayedItem, len(entries))
	for index, entry := range entries {
		if entry.Inspectable {
			items[index] = library.PlayedItem{Card: entry.CardID, Chapter: entry.ChapterKey, Track: entry.TrackKey}
		}
	}
	for index, art := range source.PlayedArt(ctx, items) {
		if index >= len(entries) || items[index].Card == "" {
			continue
		}
		entries[index].CoverURL, entries[index].IconURL, entries[index].ChapterLabel = art.CoverURL, art.IconURL, art.Label
		if art.WebIcon {
			entries[index].IconURL = WebIconPath(entries[index].CardID, entries[index].ChapterKey, entries[index].TrackKey)
		}
	}
}

// Dates are explicit UTC instants supplied by the browser's local date picker.
func historyFilter(r *http.Request, now time.Time) (history.Filter, bool) {
	q := r.URL.Query()
	f := history.Filter{From: now.AddDate(0, 0, -7).UnixMilli(), To: now.UnixMilli() + 1, Player: q.Get("player"), Search: strings.TrimSpace(q.Get("search"))}
	if len(f.Player) > 128 || !utf8.ValidString(f.Search) || len(f.Search) > 512 {
		return f, false
	}
	for key, dest := range map[string]*int64{"from": &f.From, "to": &f.To} {
		if raw := q.Get(key); raw != "" {
			at, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return f, false
			}
			*dest = at.UnixMilli()
		}
	}
	if f.From < 0 || f.To <= f.From || f.To > 253402300799999 {
		return f, false
	}
	return historyCursor(f, q.Get("cursor"))
}

func historyCursor(f history.Filter, cursor string) (history.Filter, bool) {
	if cursor == "" {
		return f, true
	}
	parts := strings.SplitN(cursor, ":", 2)
	if len(parts) != 2 || len(parts[1]) == 0 || len(parts[1]) > 100 {
		return f, false
	}
	at, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || at <= 0 || at > 253402300799999 {
		return f, false
	}
	f.CursorTime, f.CursorID = at, parts[1]
	return f, true
}
