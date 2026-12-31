package storage

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/players"
)

func point(id, player string, at, seconds int64) bookmarks.Point {
	return bookmarks.Point{ID: id, CardID: "A", PlayerID: player, ChapterKey: "c", TrackKey: "t", ChapterTitle: "Chapter", Position: seconds, ObservedAt: at}
}

func TestBookmarkMigrationPreservesSchemaElevenHistoryAndLibrary(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:11], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "history_v12.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	heads, err := s.HistoryHeads(t.Context())
	if err != nil || len(heads) != 1 || heads[0].EndedAt != 2000 {
		t.Fatal(heads, err)
	}
	view, err := cardReader(s).Bookmark(t.Context(), "CardA")
	if err != nil || view.Enabled || view.Revision != 0 || len(view.Points) != 0 {
		t.Fatal(view, err)
	}
}

func TestBookmarkOptInDisableAndStaleSettingGuards(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	if err := cardReader(s).SaveBookmarkObservations(t.Context(), []bookmarks.Point{point("before", "a", 900, 40)}); err != nil {
		t.Fatal(err)
	}
	view, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: true, Now: 1000})
	if err != nil || !view.Enabled {
		t.Fatal(view, err)
	}
	if err := cardReader(s).SaveBookmarkObservations(t.Context(), []bookmarks.Point{point("queued-before", "a", 999, 50), point("after", "a", 1100, 60)}); err != nil {
		t.Fatal(err)
	}
	view, err = cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || len(view.Points) != 1 || view.Points[0].Position != 60 {
		t.Fatal(view, err)
	}
	assertDisableAndReenable(t, s)
}

func assertDisableAndReenable(t *testing.T, s *Store) {
	t.Helper()
	if _, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: false, Revision: 0, Now: 1200}); !errors.Is(err, bookmarks.ErrChanged) {
		t.Fatal("stale setting accepted", err)
	}
	if _, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: false, Revision: 1, Now: 1200}); err != nil {
		t.Fatal(err)
	}
	if err := cardReader(s).SaveBookmarkObservations(t.Context(), []bookmarks.Point{point("after", "a", 1300, 80)}); err != nil {
		t.Fatal(err)
	}
	view, err := cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || view.Enabled || view.Points[0].Position != 60 {
		t.Fatal("disabled recording changed bookmark", view, err)
	}
	if _, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: true, Revision: 2, Now: 1400}); err != nil {
		t.Fatal(err)
	}
	if err := cardReader(s).SaveBookmarkObservations(t.Context(), []bookmarks.Point{point("after", "a", 1350, 90)}); err != nil {
		t.Fatal(err)
	}
	view, err = cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || view.Points[0].Position != 60 {
		t.Fatal("re-enable replayed disabled-period observation", view, err)
	}
}

func TestBookmarksKeepRecoveryPointsAcrossPlayersRetentionAndRestart(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	if _, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: true, Now: 1}); err != nil {
		t.Fatal(err)
	}
	var observations []bookmarks.Point
	for i := range 6 {
		observations = append(observations, point(fmt.Sprint(i), "a", int64(1000+i), int64(40+i)))
	}
	observations = append(observations, point("second-player", "b", 2000, 3))
	if err := cardReader(s).SaveBookmarkObservations(t.Context(), observations); err != nil {
		t.Fatal(err)
	}
	view, err := cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || len(view.Points) != 4 || view.Points[0].PlayerID != "b" || view.Points[1].Position != 45 {
		t.Fatal(view, err)
	}
	if err := s.SaveHistory(t.Context(), nil, 9000); err != nil {
		t.Fatal(err)
	}
	view, err = cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || len(view.Points) != 4 {
		t.Fatal("history retention pruned bookmark", view, err)
	}
	assertHiddenBookmarkSources(t, s)
}

func assertHiddenBookmarkSources(t *testing.T, s *Store) {
	t.Helper()
	change := players.Change{Revision: 1, Players: []players.Preference{{ID: "a"}, {ID: "b", Hidden: true}}}
	if _, err := s.PutPlayerPreferences(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	view, err := cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || len(view.Points) != 3 || view.Points[0].PlayerID != "a" {
		t.Fatal("hidden source leaked", view, err)
	}
	points, err := cardReader(s).BookmarkPoints(t.Context())
	if err != nil || len(points) != 1 || points[0].PlayerID != "a" {
		t.Fatal(points, err)
	}
}

func TestBookmarkDatabaseReopenAndMonotonicUpdates(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, closeStore := colourStore(t, root)
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	if _, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "CardA", Enabled: true, Now: 1}); err != nil {
		t.Fatal(err)
	}
	p := point("session", "a", 2000, 50)
	p.CardID = "CardA"
	if err := cardReader(s).SaveBookmarkObservations(t.Context(), []bookmarks.Point{p}); err != nil {
		t.Fatal(err)
	}
	p.ObservedAt = 1000
	p.Position = 0
	if err := cardReader(s).SaveBookmarkObservations(t.Context(), []bookmarks.Point{p}); err != nil {
		t.Fatal(err)
	}
	closeStore()
	s = openTestStore(t, root)
	view, err := cardReader(s).Bookmark(t.Context(), "CardA")
	if err != nil || len(view.Points) != 1 || view.Points[0].Position != 50 {
		t.Fatal(view, err)
	}
}

func TestBookmarkCollectorConcurrentFlushAndPublication(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	if _, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: true, Now: 1}); err != nil {
		t.Fatal(err)
	}
	collector := bookmarks.NewCollector(cardReader(s), slog.New(slog.DiscardHandler), "concurrent")
	var workers sync.WaitGroup
	workers.Go(func() {
		for i := range 100 {
			pos := int64(i)
			collector.Update("ready", []actor.Snapshot{{Player: actor.Identity{ID: "a"}, Connection: "online", Playback: "playing", CardID: "A", ChapterKey: "c", TrackKey: "t", Position: &pos, PositionObservedAt: 1000 + int64(i)}})
		}
	})
	workers.Go(func() {
		for range 20 {
			if err := collector.Flush(t.Context()); err != nil {
				t.Error(err)
			}
		}
	})
	workers.Wait()
	if err := collector.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	view, err := cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || len(view.Points) != 1 || view.Points[0].Position != 99 {
		t.Fatal("lost concurrent position", view, err)
	}
}
