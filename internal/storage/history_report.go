package storage

import (
	"context"
	"strconv"

	"kitandbard/internal/history"
	"kitandbard/internal/storage/playersdb"
)

func (r *PlayerReports) History(ctx context.Context, filter history.Filter) (history.Page, error) {
	if filter.Search != "" {
		return r.searchHistory(ctx, filter)
	}
	rows, err := playersdb.New(r.read).ListHistory(ctx, playersdb.ListHistoryParams{
		FromTime: filter.From, ToTime: filter.To, Player: filter.Player, CursorTime: filter.CursorTime, CursorID: filter.CursorID,
	})
	if err != nil {
		return history.Page{}, err
	}
	page := history.Page{Entries: make([]history.Entry, 0, min(100, len(rows)))}
	if len(rows) > 100 {
		last := rows[99]
		page.Next = strconv.FormatInt(last.StartedAt, 10) + ":" + last.ID
		rows = rows[:100]
	}
	for _, row := range rows {
		page.Entries = append(page.Entries, reportHistoryEntry(playersdb.HistoryReportRow(row)))
	}
	if err := r.enrichHistory(ctx, page.Entries); err != nil {
		return history.Page{}, err
	}
	return page, nil
}

func (r *PlayerReports) HistoryReport(ctx context.Context, f history.Filter) ([]history.Entry, error) {
	rows, err := playersdb.New(r.read).HistoryReport(ctx, playersdb.HistoryReportParams{FromTime: f.From, ToTime: f.To, Player: f.Player})
	if err != nil {
		return nil, err
	}
	if len(rows) > history.ReportLimit {
		return nil, history.ErrReportTooLarge
	}
	entries := make([]history.Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, reportHistoryEntry(row))
	}
	if err := r.enrichHistory(ctx, entries); err != nil {
		return nil, err
	}
	matched := history.SearchEntries(entries, f.Search)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return matched, nil
}

func reportHistoryEntry(row playersdb.HistoryReportRow) history.Entry {
	return history.Entry{ID: row.ID, PlayerID: row.PlayerID,
		CardID: row.CardID, ChapterKey: row.ChapterKey, TrackKey: row.TrackKey, ChapterTitle: row.ChapterTitle,
		TrackTitle: row.TrackTitle, StartedAt: row.StartedAt, EndedAt: row.EndedAt,
		PlayerName: row.PlayerName, CardTitle: row.CardTitle, Source: readPlaybackSource(row.PlaybackSource), SourceStartedAt: row.SourceStartedAt, InsertionObservedAt: row.InsertionObservedAt, PausedAt: row.PausedAt, ResumedAt: row.ResumedAt,
		Book: readBookPlace(row.BookPlace)}
}

func (r *PlayerReports) enrichHistory(ctx context.Context, entries []history.Entry) error {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.CardID)
	}
	titles, err := r.reportTitles(ctx, ids)
	if err != nil {
		return err
	}
	for i := range entries {
		entry := &entries[i]
		if title, found := titles[entry.CardID]; entry.CardID != "" && found {
			entry.CardTitle, entry.Inspectable = title, true
		}
	}
	return ctx.Err()
}

// Search the entire bounded, enriched range before applying the page cursor.
func (r *PlayerReports) searchHistory(ctx context.Context, filter history.Filter) (history.Page, error) {
	entries, err := r.HistoryReport(ctx, filter)
	if err != nil {
		return history.Page{}, err
	}
	page := history.Page{Entries: make([]history.Entry, 0, 100)}
	for _, entry := range entries {
		if filter.CursorTime != 0 && (entry.StartedAt > filter.CursorTime ||
			(entry.StartedAt == filter.CursorTime && entry.ID >= filter.CursorID)) {
			continue
		}
		if len(page.Entries) == 100 {
			last := page.Entries[99]
			page.Next = strconv.FormatInt(last.StartedAt, 10) + ":" + last.ID
			break
		}
		page.Entries = append(page.Entries, entry)
	}
	return page, nil
}

func (r *PlayerReports) HistoryPlaySends(ctx context.Context, f history.Filter) ([]history.PlaySend, error) {
	rows, err := playersdb.New(r.read).HistoryPlaySends(ctx, playersdb.HistoryPlaySendsParams{FromTime: f.From, ToTime: f.To, Player: f.Player})
	if err != nil {
		return nil, err
	}
	if len(rows) > history.ReportLimit {
		return nil, history.ErrReportTooLarge
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.CardID)
	}
	titles, err := r.reportTitles(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make([]history.PlaySend, 0, len(rows))
	for _, row := range rows {
		title := row.CardTitle
		if current := titles[row.CardID]; current != "" {
			title = current
		}
		if len(history.SearchEntries([]history.Entry{{CardID: row.CardID, CardTitle: title}}, f.Search)) > 0 {
			result = append(result, history.PlaySend{PlayerID: row.PlayerID, CardID: row.CardID, SentAt: row.SentAt,
				PlayerName: row.PlayerName, CardTitle: title, Matched: row.Matched})
		}
	}
	return result, ctx.Err()
}
