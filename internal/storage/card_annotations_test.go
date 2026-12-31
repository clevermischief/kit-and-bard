package storage

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func TestAnnotationMigrationPreservesSchemaEightData(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:8], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCardDetail(t.Context(), "CardA", 1, yoto.CardDetail{Card: yoto.LibraryCard{ID: "CardA", Title: "Invented story"}}); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.CachedCardDetail(t.Context(), "CardA", 1); err != nil || !found {
		t.Fatal("lost schema eight metadata", err)
	}
	a, err := s.Annotation(t.Context(), "CardA")
	if err != nil || a.Pinned || a.Notes != "" || a.Revision != 0 {
		t.Fatal("new card annotations not empty", err)
	}
}

func TestAnnotationsSurviveSyncRestartAndTemporaryRemoval(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, closeStore := colourStore(t, root)
	snapshot := library.Snapshot{Cards: []yoto.LibraryCard{{ID: "A", Title: "Story", Kind: "myo"}}, SyncedAt: 1}
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	notes := "Caf\u00e9 \U0001f319\n<script>literal</script>\t'quoted'"
	saved, err := s.SaveAnnotation(t.Context(), library.Annotation{Visibility: "archived", CardID: "A", Pinned: true, Notes: notes})
	if err != nil || saved.Revision != 1 {
		t.Fatal("save failed", err)
	}
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	closeStore()
	s = openTestStore(t, root)
	loaded, err := s.Annotation(t.Context(), "A")
	if err != nil || loaded != saved {
		t.Fatal("annotation lost after sync/restart", err)
	}
	summaries, err := s.LoadAnnotations(t.Context())
	if err != nil || len(summaries) != 1 || !summaries[0].Pinned || !summaries[0].HasNotes {
		t.Fatal("summary lost", err)
	}
	assertRemovedAnnotationRetained(t, s, snapshot, saved)
}
func assertRemovedAnnotationRetained(t *testing.T, s *Store, snapshot library.Snapshot, saved library.Annotation) {
	t.Helper()
	if err := s.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Annotation(t.Context(), "A"); !errors.Is(err, library.ErrCardMissing) {
		t.Fatal("removed card readable", err)
	}
	if _, err := s.SaveAnnotation(t.Context(), saved); !errors.Is(err, library.ErrCardMissing) {
		t.Fatal("removed card writable", err)
	}
	rows, err := s.LoadAnnotations(t.Context())
	if err != nil || len(rows) != 0 {
		t.Fatal("removed pin listed", err)
	}
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.Annotation(t.Context(), "A")
	if err != nil || loaded != saved {
		t.Fatal("removed/readded card lost personal data", err)
	}
}

func TestAnnotationVersionsRejectStaleAndMissingWrites(t *testing.T) {
	t.Parallel()
	s, closeStore := colourStore(t, t.TempDir())
	defer closeStore()
	if err := s.SaveLibrary(t.Context(), library.Snapshot{Cards: []yoto.LibraryCard{{ID: "A", Title: "Story", Kind: "myo"}}, SyncedAt: 1}); err != nil {
		t.Fatal(err)
	}
	saved, err := s.SaveAnnotation(t.Context(), library.Annotation{Visibility: "library", CardID: "A", Pinned: true, Notes: "Original"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAnnotation(t.Context(), library.Annotation{Visibility: "library", CardID: "A", Notes: "Stale"}); !errors.Is(err, library.ErrAnnotationConflict) {
		t.Fatal("stale save overwrote", err)
	}
	saved.Pinned = false
	saved.Notes = ""
	cleared, err := s.SaveAnnotation(t.Context(), saved)
	if err != nil || cleared.Revision != 2 {
		t.Fatal("clear failed", err)
	}
	loaded, err := s.Annotation(t.Context(), "A")
	if err != nil || loaded != cleared {
		t.Fatal("clear lost revision", err)
	}
	for _, a := range []library.Annotation{{CardID: "A", Revision: 2, Notes: strings.Repeat("x", 4001)}, {CardID: "A", Revision: -1}, {CardID: "A", Notes: "bad\x00"}, {CardID: "../oops"}} {
		if _, err := s.SaveAnnotation(t.Context(), a); !errors.Is(err, library.ErrAnnotationInvalid) {
			t.Fatal("invalid annotation saved", err)
		}
	}
}
