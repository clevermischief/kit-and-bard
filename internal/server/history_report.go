package server

import (
	"bytes"
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Keep local-calendar reports available in the minimal production image.

	"kitandbard/internal/history"
)

type HistoryReportSource interface {
	HistoryReport(context.Context, history.Filter) ([]history.Entry, error)
}

func (a *accountHandlers) historyReport(w http.ResponseWriter, r *http.Request) {
	f, ok := a.activityFilter(r)
	if !ok || f.CursorID != "" || f.To-f.From > 3661*24*time.Hour.Milliseconds() {
		apiError(w, http.StatusBadRequest, "invalid_history_filter")
		return
	}
	zone := r.URL.Query().Get("timezone")
	if r.URL.Query().Get("first_day") != "" {
		zone = a.activityLocation().String()
	} else if zone == "" {
		zone = "UTC"
	}
	location, err := time.LoadLocation(zone)
	if err != nil || len(zone) > 100 || zone == "Local" {
		apiError(w, http.StatusBadRequest, "invalid_history_filter")
		return
	}
	source, ok := a.opts.History.(HistoryReportSource)
	if !ok {
		apiError(w, http.StatusServiceUnavailable, "history_unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	entries, err := source.HistoryReport(ctx, sessionLookback(f))
	if err != nil {
		historyReadError(w, err)
		return
	}
	sends := []history.PlaySend{}
	if journal, ok := a.opts.History.(historyPlaySendSource); ok {
		sends, err = journal.HistoryPlaySends(ctx, f)
		if err != nil {
			historyReadError(w, err)
			return
		}
	}
	if strings.HasSuffix(r.URL.Path, ".csv") {
		writeHistoryCSV(w, entries, f, sends...)
		return
	}
	summary := history.Summarize(entries, f, location)
	summary.PlaySends = sends
	replyJSON(w, http.StatusOK, summary)
}

func writeHistoryCSV(w http.ResponseWriter, entries []history.Entry, f history.Filter, sends ...history.PlaySend) {
	var output bytes.Buffer
	c := csv.NewWriter(&output)
	_ = c.Write([]string{"player_id", "player_name", "card_id", "card_title", "chapter_key", "chapter_title", "track_key", "track_title", "reported_start_utc", "reported_end_utc", "observed_milliseconds_in_range", "playback_source", "insertion_observed_utc", "paused_utc", "resumed_utc", "record_kind", "play_send_matched"})
	for _, e := range entries {
		if e.EndedAt < f.From || e.StartedAt >= f.To {
			continue
		}
		row := []string{e.PlayerID, e.PlayerName, e.CardID, e.CardTitle, e.ChapterKey, e.ChapterTitle, e.TrackKey, e.TrackTitle,
			time.UnixMilli(e.StartedAt).UTC().Format(time.RFC3339Nano), time.UnixMilli(e.EndedAt).UTC().Format(time.RFC3339Nano),
			strconv.FormatInt(history.ObservedMilliseconds(e, f), 10), history.PlaybackController(e.Source), optionalHistoryTime(e.InsertionObservedAt), optionalHistoryTime(e.PausedAt), optionalHistoryTime(e.ResumedAt), "playback", ""}
		for i, value := range row {
			row[i] = csvText(value)
		}
		_ = c.Write(row) // bytes.Buffer cannot fail.
	}
	for _, send := range sends {
		row := []string{send.PlayerID, send.PlayerName, send.CardID, send.CardTitle, "", "", "", "",
			optionalHistoryTime(send.SentAt), "", "", "", "", "", "", "play_sent", strconv.FormatBool(send.Matched)}
		for i, value := range row {
			row[i] = csvText(value)
		}
		_ = c.Write(row)
	}
	c.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="kit-and-bard-history.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(output.Bytes())
}

// CSV quoting alone does not stop spreadsheet formulas in account-controlled names.
func csvText(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") {
		return "'" + value
	}
	return value
}

func optionalHistoryTime(at int64) string {
	if at == 0 {
		return ""
	}
	return time.UnixMilli(at).UTC().Format(time.RFC3339Nano)
}
