package storage

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func TestCardDetailMigrationPreservesVersionSevenLibrary(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:7], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.LoadLibrary(t.Context())
	if err != nil || len(loaded.Cards) != 1 || loaded.Cards[0].Title != "Invented story" || loaded.SyncedAt != 1800000000000 {
		t.Fatal("migration lost library")
	}
}

func TestCardDetailsSurviveSyncAndRestartButNotRemoval(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, closeStore := colourStore(t, root)
	version := int64(1)
	card := yoto.LibraryCard{ID: "CardA", Title: "Invented story", Kind: "myo", ChangedAt: &version}
	snapshot := library.Snapshot{Cards: []yoto.LibraryCard{card}, SyncedAt: 1800000000000}
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	detail := yoto.CardDetail{Card: card, ContentsAvailable: true, Chapters: []yoto.CardChapter{{Key: "chapter", Tracks: []yoto.CardTrack{{Key: "track", IconURL: "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh"}}}}}
	if err := s.SaveCardDetail(t.Context(), card.ID, version, detail); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	closeStore()
	s = openTestStore(t, root)
	cached, found, err := s.CachedCardDetail(t.Context(), card.ID, version)
	if err != nil || !found || cached.Chapters[0].Tracks[0].Key != "track" {
		t.Fatal("cache lost on unchanged sync or restart")
	}
	if _, found, err := s.CachedCardDetail(t.Context(), card.ID, 2); err != nil || found {
		t.Fatal("changed version used stale cache")
	}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 1800000001000}); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.CachedCardDetail(t.Context(), card.ID, version); err != nil || found {
		t.Fatal("removed card retained detail cache")
	}
}

func TestCardDetailKeepsSourceAndRefetchesRowsWithout(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, closeStore := colourStore(t, root)
	defer closeStore()
	version := int64(1)
	card := yoto.LibraryCard{ID: "CardA", Title: "Invented story", Kind: "myo", ChangedAt: &version}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{Cards: []yoto.LibraryCard{card}, SyncedAt: 1800000000000}); err != nil {
		t.Fatal(err)
	}
	source := json.RawMessage(`{"card":{"cardId":"CardA","title":"Invented story","futureField":1}}`)
	detail := yoto.CardDetail{Card: card, Chapters: []yoto.CardChapter{}, Source: source}
	if err := s.SaveCardDetail(t.Context(), card.ID, version, detail); err != nil {
		t.Fatal(err)
	}
	cached, found, err := s.CachedCardDetail(t.Context(), card.ID, version)
	if err != nil || !found || string(cached.Source) != string(source) {
		t.Fatalf("source not kept: %v %v %s", found, err, cached.Source)
	}
	// A row from an older cache has no source and must be read again once.
	if _, err := s.tenant.write.ExecContext(t.Context(), `UPDATE card_details SET body = json_remove(body, '$.source', '$.source_omitted')`); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.CachedCardDetail(t.Context(), card.ID, version); err != nil || found {
		t.Fatal("legacy row without source was treated as complete")
	}
	huge := json.RawMessage(`{"card":{"pad":"` + strings.Repeat("x", 3<<20) + `"}}`)
	if err := s.SaveCardDetail(t.Context(), card.ID, version, yoto.CardDetail{Card: card, Chapters: []yoto.CardChapter{}, Source: huge}); err != nil {
		t.Fatal(err)
	}
	if cached, found, err := s.CachedCardDetail(t.Context(), card.ID, version); err != nil || !found || len(cached.Source) != 0 {
		t.Fatal("oversized source should be omitted, not refetched forever")
	}
}
