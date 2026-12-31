package storage

import (
	"errors"
	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
	"testing"
)

func TestBulkArchiveRollsBackConflictsAndPreservesNotes(t *testing.T) {
	t.Parallel()
	s, closeStore := colourStore(t, t.TempDir())
	defer closeStore()
	cards := []yoto.LibraryCard{{ID: "A", Title: "A", Kind: "myo"}, {ID: "B", Title: "B", Kind: "myo"}, {ID: "C", Title: "C", Kind: "myo"}}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{Cards: cards, SyncedAt: 1}); err != nil {
		t.Fatal(err)
	}
	a, err := s.SaveAnnotation(t.Context(), library.Annotation{CardID: "A", Visibility: "library", Pinned: true, Notes: "Keep notes"})
	if err != nil {
		t.Fatal(err)
	}
	change := library.VisibilityChange{Visibility: "archived", Cards: []library.CardRevision{{CardID: "A", Revision: 1}, {CardID: "B", Revision: 0}, {CardID: "C", Revision: 1}}}
	if _, err := s.SaveVisibility(t.Context(), change); !errors.Is(err, library.ErrAnnotationConflict) {
		t.Fatal("stale batch accepted", err)
	}
	actual, err := s.Annotation(t.Context(), "A")
	if err != nil || actual != a {
		t.Fatal("batch partially committed", err)
	}
	b, err := s.Annotation(t.Context(), "B")
	if err != nil || b.Revision != 0 || b.Visibility != "library" {
		t.Fatal("batch inserted partial annotation", err)
	}
	change.Cards[2].Revision = 0
	saved, err := s.SaveVisibility(t.Context(), change)
	if err != nil || len(saved.Cards) != 3 {
		t.Fatal("batch archive failed", err)
	}
	assertBulkArchivedAndRestore(t, s, change, saved)
}
func assertBulkArchivedAndRestore(t *testing.T, s *Store, change library.VisibilityChange, saved library.Annotations) {
	t.Helper()
	for _, summary := range saved.Cards {
		if summary.Visibility != "archived" {
			t.Fatal("card not archived")
		}
		record, err := s.Annotation(t.Context(), summary.CardID)
		if err != nil || record.Revision != summary.Revision {
			t.Fatal("batch revision lost", err)
		}
		if record.CardID == "A" && (!record.Pinned || record.Notes != "Keep notes") {
			t.Fatal("archive changed pin/notes")
		}
	}
	change.Visibility = "library"
	for index := range change.Cards {
		change.Cards[index].Revision = saved.Cards[index].Revision
	}
	if _, err := s.SaveVisibility(t.Context(), change); err != nil {
		t.Fatal("batch restore failed", err)
	}
}
