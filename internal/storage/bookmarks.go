package storage

import (
	"context"
	"database/sql"
	"errors"

	"kitandbard/internal/bookmarks"
	"kitandbard/internal/storage/playersdb"
)

func bookmarkView(ctx context.Context, q *playersdb.Queries, id string) (bookmarks.View, error) {
	setting, err := q.BookmarkSetting(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return bookmarks.View{}, bookmarks.ErrUnavailable
	}
	if err != nil {
		return bookmarks.View{}, err
	}
	rows, err := q.VisibleBookmarkPoints(ctx, id)
	if err != nil {
		return bookmarks.View{}, err
	}
	view := bookmarks.View{CardID: id, Enabled: setting.Enabled == 1, Revision: setting.Revision, Points: []bookmarks.Point{}}
	for _, p := range rows {
		view.Points = append(view.Points, bookmarkPoint(p.BookmarkPoint, p.PlayerName))
	}
	return view, nil
}

func bookmarkPoint(p playersdb.BookmarkPoint, name string) bookmarks.Point {
	return bookmarks.Point{ID: p.ID, CardID: p.CardID, PlayerID: p.PlayerID, PlayerName: name, ChapterKey: p.ChapterKey, TrackKey: p.TrackKey,
		ChapterTitle: p.ChapterTitle, TrackTitle: p.TrackTitle, Position: p.Position, ObservedAt: p.ObservedAt}
}

func (s *PlayerCards) readBookmark(ctx context.Context, id string) (bookmarks.View, error) {
	tx, err := s.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return bookmarks.View{}, err
	}
	defer func() { _ = tx.Rollback() }()
	view, err := bookmarkView(ctx, playersdb.New(tx), id)
	if err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func (s *PlayerCards) saveBookmark(ctx context.Context, change bookmarks.Change) (bookmarks.View, error) {
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return bookmarks.View{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	count, err := q.SaveBookmarkSetting(ctx, playersdb.SaveBookmarkSettingParams{CardID: change.CardID, Enabled: boolInt(change.Enabled), ExpectedRevision: change.Revision, Now: change.Now})
	if err != nil {
		return bookmarks.View{}, err
	}
	if count != 1 {
		return bookmarks.View{}, bookmarks.ErrChanged
	}
	view, err := bookmarkView(ctx, q, change.CardID)
	if err != nil {
		return view, err
	}
	return view, tx.Commit()
}

func (s *PlayerCards) saveObservations(ctx context.Context, points []bookmarks.Point, allowed map[string]LibraryCardAccess) error {
	tx, err := s.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	cards := make(map[string]bool)
	for _, p := range points {
		if _, current := allowed[p.CardID]; !current {
			continue
		}
		err := q.SaveBookmarkPoint(ctx, playersdb.SaveBookmarkPointParams{ID: p.ID, CardID: p.CardID, PlayerID: p.PlayerID, ChapterKey: p.ChapterKey, TrackKey: p.TrackKey,
			ChapterTitle: p.ChapterTitle, TrackTitle: p.TrackTitle, Position: p.Position, ObservedAt: p.ObservedAt})
		if err != nil {
			return err
		}
		cards[p.CardID] = true
	}
	for id := range cards {
		if err := q.PruneBookmarkPoints(ctx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *PlayerCards) readBookmarkPoints(ctx context.Context, ids string) ([]bookmarks.Point, error) {
	rows, err := playersdb.New(s.read).LatestVisibleBookmarks(ctx, ids)
	if err != nil {
		return nil, err
	}
	points := make([]bookmarks.Point, 0, len(rows))
	for _, p := range rows {
		points = append(points, bookmarkPoint(p.BookmarkPoint, p.PlayerName))
	}
	return points, nil
}
