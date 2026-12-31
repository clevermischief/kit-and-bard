package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"kitandbard/internal/history"
	"kitandbard/internal/listening"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

// Daily listening totals and finished cards belong to Players, beside History.
const (
	listeningSettingsKey = "listening"
	listeningStateKey    = "listening.state"
)

func (s *Store) ListeningState(ctx context.Context) (listening.State, listening.ListeningSettings, error) {
	var state listening.State
	var settings listening.ListeningSettings
	for key, target := range map[string]any{listeningStateKey: &state, listeningSettingsKey: &settings} {
		raw, found, err := s.Setting(ctx, key)
		if err != nil {
			return state, settings, err
		}
		if found {
			if err := json.Unmarshal(raw, target); err != nil {
				return state, settings, err
			}
		}
	}
	return state, settings, nil
}

func (s *Store) SaveListeningState(ctx context.Context, state listening.State) error {
	return s.putJSONSetting(ctx, listeningStateKey, state)
}

func (s *Store) SaveListeningSettings(ctx context.Context, settings listening.ListeningSettings) error {
	return s.putJSONSetting(ctx, listeningSettingsKey, settings)
}

func (s *Store) putJSONSetting(ctx context.Context, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.PutSetting(ctx, key, raw)
}

func (s *Store) ListeningRows(ctx context.Context, from, to int64) ([]history.Entry, error) {
	rows, err := playersdb.New(s.tenant.read).ListeningRows(ctx, playersdb.ListeningRowsParams{FromTime: from, ToTime: to})
	if err != nil {
		return nil, err
	}
	if len(rows) > history.ReportLimit {
		return nil, history.ErrReportTooLarge
	}
	entries := make([]history.Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, history.Entry{ID: row.ID, PlayerID: row.PlayerID, CardID: row.CardID, ChapterKey: row.ChapterKey, ChapterTitle: row.ChapterTitle,
			StartedAt: row.StartedAt, EndedAt: row.EndedAt, Source: readPlaybackSource(row.PlaybackSource), SourceStartedAt: row.SourceStartedAt})
	}
	return entries, nil
}

func (s *Store) ListeningCardRows(ctx context.Context, card, scope string, from int64) ([]history.Entry, error) {
	rows, err := playersdb.New(s.tenant.read).ListeningCardRows(ctx, playersdb.ListeningCardRowsParams{CardID: card, Scope: scope, FromTime: from})
	if err != nil {
		return nil, err
	}
	entries := make([]history.Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, history.Entry{ID: row.ID, PlayerID: row.PlayerID, CardID: row.CardID, ChapterKey: row.ChapterKey, StartedAt: row.StartedAt, EndedAt: row.EndedAt})
	}
	return entries, nil
}

func (s *Store) ListeningPlayed(ctx context.Context, since int64) ([]listening.Played, error) {
	rows, err := playersdb.New(s.tenant.read).ListeningPlayed(ctx, since)
	if err != nil {
		return nil, err
	}
	played := make([]listening.Played, 0, len(rows))
	for _, row := range rows {
		played = append(played, listening.Played{CardID: row.CardID, PlayerID: row.PlayerID})
	}
	return played, nil
}

func (s *Store) FirstListeningRow(ctx context.Context) (int64, error) {
	return playersdb.New(s.tenant.read).FirstListeningRow(ctx)
}

func (s *Store) ReplaceListeningDays(ctx context.Context, first, last string, days []listening.DayCard) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	if err := q.DeleteListeningDays(ctx, playersdb.DeleteListeningDaysParams{FirstDay: first, LastDay: last}); err != nil {
		return err
	}
	for _, d := range days {
		hours, err := json.Marshal(d.Hours)
		if err != nil {
			return err
		}
		if err := q.AddListeningDay(ctx, playersdb.AddListeningDayParams{Day: d.Day, PlayerID: d.PlayerID, CardID: d.CardID,
			Milliseconds: d.Milliseconds, Chapters: d.Chapters, Sessions: d.Sessions, Hours: string(hours)}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListeningDays(ctx context.Context, player string) ([]listening.DayCard, error) {
	rows, err := playersdb.New(s.tenant.read).ListeningDays(ctx, player)
	if err != nil {
		return nil, err
	}
	days := make([]listening.DayCard, 0, len(rows))
	for _, row := range rows {
		day := listening.DayCard{Day: row.Day, PlayerID: row.PlayerID, CardID: row.CardID, Milliseconds: row.Milliseconds, Chapters: row.Chapters, Sessions: row.Sessions}
		if err := json.Unmarshal([]byte(row.Hours), &day.Hours); err != nil {
			return nil, err
		}
		days = append(days, day)
	}
	return days, nil
}

func (s *Store) LastListeningFinish(ctx context.Context, scope, card string) (*listening.Finish, error) {
	row, err := playersdb.New(s.tenant.read).LastListeningFinish(ctx, playersdb.LastListeningFinishParams{Scope: scope, CardID: card})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil //nolint:nilnil // No finish yet is an ordinary answer.
	}
	if err != nil {
		return nil, err
	}
	finish, err := listeningFinish(row)
	return &finish, err
}

func listeningFinish(row playersdb.ListeningFinish) (listening.Finish, error) {
	finish := listening.Finish{Scope: row.Scope, CardID: row.CardID, At: row.FinishedAt, RowStart: row.RowStart, Chapters: row.Chapters}
	return finish, json.Unmarshal([]byte(row.Ticked), &finish.Ticked)
}

func (s *Store) AddListeningFinishes(ctx context.Context, finishes []listening.Finish) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	for _, f := range finishes {
		ticked, err := json.Marshal(f.Ticked)
		if err != nil {
			return err
		}
		if err := q.AddListeningFinish(ctx, playersdb.AddListeningFinishParams{Scope: f.Scope, CardID: f.CardID, FinishedAt: f.At,
			RowStart: f.RowStart, Chapters: f.Chapters, Ticked: string(ticked)}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListeningFinishes(ctx context.Context, scope string) ([]listening.Finish, error) {
	rows, err := playersdb.New(s.tenant.read).ListeningFinishes(ctx, scope)
	if err != nil {
		return nil, err
	}
	finishes := make([]listening.Finish, 0, len(rows))
	for _, row := range rows {
		finish, err := listeningFinish(row)
		if err != nil {
			return nil, err
		}
		finishes = append(finishes, finish)
	}
	return finishes, nil
}

func (s *Store) PruneListening(ctx context.Context, firstDay string, before int64) error {
	q := playersdb.New(s.tenant.write)
	if err := q.PruneListeningDays(ctx, firstDay); err != nil {
		return err
	}
	return q.PruneListeningFinishes(ctx, before)
}

func (s *Store) ListeningPlayers(ctx context.Context) ([]listening.ListeningPlayer, error) {
	rows, err := playersdb.New(s.tenant.read).ListeningPlayerNames(ctx)
	if err != nil {
		return nil, err
	}
	players := make([]listening.ListeningPlayer, 0, len(rows))
	for _, row := range rows {
		players = append(players, listening.ListeningPlayer{PlayerID: row.DeviceID, Name: row.Name})
	}
	return players, nil
}

// ListeningChapters reads the chapters of saved cards, in their order on the card.
func (r *LibraryReportMetadata) ListeningChapters(ctx context.Context, ids []string) (map[string][]listening.Chapter, error) {
	chapters := make(map[string][]listening.Chapter)
	for start := 0; start < len(ids); start += 256 {
		raw, err := json.Marshal(ids[start:min(start+256, len(ids))])
		if err != nil {
			return nil, err
		}
		rows, err := librarydb.New(r.read).CardChapterLengths(ctx, string(raw))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			chapters[row.CardID] = append(chapters[row.CardID], listening.Chapter{Key: row.ChapterKey, Seconds: row.Seconds})
		}
	}
	return chapters, nil
}

// ListeningTitles names cards: the Library's title, else the last one a player's card had.
func (r *PlayerReports) ListeningTitles(ctx context.Context, ids []string) (map[string]string, error) {
	titles, err := r.reportTitles(ctx, ids)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := playersdb.New(r.read).ListeningKnownTitles(ctx, string(raw))
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if titles[row.CardID] == "" {
			titles[row.CardID] = row.Title
		}
	}
	return titles, nil
}
