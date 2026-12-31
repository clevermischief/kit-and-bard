package storage

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"kitandbard/internal/bookmarks"
	"kitandbard/internal/history"
	"kitandbard/internal/storage/playersdb"
)

func cardReader(store *Store) *PlayerCards {
	return store.PlayerCards(store.LibraryAdmission())
}

func separateCardStores(t *testing.T, source *Store) *PlayerCards {
	t.Helper()
	root := t.TempDir()
	snapshot := filepath.Join(root, "frozen.db")
	if _, err := source.tenant.write.ExecContext(t.Context(), mustSQL("sql/backup.sql"), snapshot); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(root, "owners")
	if _, err := PrepareOwnerStores(t.Context(), snapshot, staging); err != nil {
		t.Fatal(err)
	}
	playerDB := openCardOwner(t, staging, "players")
	libraryDB := openCardOwner(t, staging, "library")
	return &PlayerCards{read: playerDB.read, write: playerDB.write,
		library: &LibraryAdmission{read: libraryDB.read, gate: make(chan struct{}, 1)}}
}

func openCardOwner(t *testing.T, root, owner string) *database {
	t.Helper()
	db, err := openDatabase(t.Context(), filepath.Join(root, owner+".db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })
	return db
}

func TestPlayerCardsUseSeparateOwnersAndFilterBeforeRecentLimit(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	for i := range 30 {
		entry := history.Entry{ID: fmt.Sprint("removed-", i), PlayerID: "a", CardID: fmt.Sprint("Removed", i), StartedAt: 20000, EndedAt: int64(30000 + i)}
		if err := s.SaveHistory(t.Context(), []history.Entry{entry}, 0); err != nil {
			t.Fatal(err)
		}
	}
	combined, separate := cardReader(s), separateCardStores(t, s)
	for _, player := range []string{"a", "b", "unknown"} {
		want, err := combined.Shortcuts(t.Context(), player, nil)
		got, otherErr := separate.Shortcuts(t.Context(), player, nil)
		if !errors.Is(err, otherErr) || !reflect.DeepEqual(want, got) {
			t.Fatal("separate shortcut stores changed eligibility/order", player, err, otherErr)
		}
		if player == "a" && (len(got.Recent) != 2 || got.Recent[0].ID != "A") {
			t.Fatal("removed recents crowded eligible cards out of the limit")
		}
	}
	compareCardBookmarks(t, combined, separate)
}

func compareCardBookmarks(t *testing.T, combined, separate *PlayerCards) {
	t.Helper()
	for _, source := range []*PlayerCards{combined, separate} {
		if _, err := source.SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: true, Now: 1}); err != nil {
			t.Fatal(err)
		}
		for i := range 6 {
			if err := source.SaveBookmarkObservations(t.Context(), []bookmarks.Point{point(fmt.Sprint(i), "a", int64(1000+i), int64(40+i))}); err != nil {
				t.Fatal(err)
			}
		}
	}
	want, err := combined.Bookmark(t.Context(), "A")
	got, otherErr := separate.Bookmark(t.Context(), "A")
	if err != nil || otherErr != nil || !reflect.DeepEqual(want, got) || len(got.Points) != 4 {
		t.Fatal("separate bookmark writes changed revisions or recovery points", err, otherErr)
	}
	wantPoints, err := combined.BookmarkPoints(t.Context())
	gotPoints, otherErr := separate.BookmarkPoints(t.Context())
	if err != nil || otherErr != nil || !reflect.DeepEqual(wantPoints, gotPoints) {
		t.Fatal("separate latest bookmark reads changed", err, otherErr)
	}
	if err := playersdb.New(separate.write).ClearListeningHistory(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err = separate.Bookmark(t.Context(), "A")
	if err != nil || len(got.Points) != 4 {
		t.Fatal("History expiry affected separately stored bookmark recovery")
	}
}
