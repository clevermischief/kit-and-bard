package storage

import (
	"errors"
	"kitandbard/internal/library"
	"path/filepath"
	"testing"
)

func TestVisibilityMigrationPreservesSchemaNinePinsAndNotes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:9], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "annotations_v9.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	a, err := s.Annotation(t.Context(), "CardA")
	if err != nil || a.Visibility != "library" || !a.Pinned || a.Notes != "Saved note" || a.Revision != 5 {
		t.Fatal("migration changed saved annotation", err)
	}
	assertVisibilityTransitions(t, s, a)
}

func assertVisibilityTransitions(t *testing.T, s *Store, a library.Annotation) {
	t.Helper()
	var err error
	for _, location := range []string{"archived", "library"} {
		old := a
		a.Visibility = location
		a, err = s.SaveAnnotation(t.Context(), a)
		if err != nil || a.Visibility != location || !a.Pinned || a.Notes != "Saved note" {
			t.Fatal("location change lost pin/note", err)
		}
		if _, err := s.SaveAnnotation(t.Context(), old); !errors.Is(err, library.ErrAnnotationConflict) {
			t.Fatal("stale update replaced location", err)
		}
	}
	a.Visibility = "invalid"
	if _, err := s.SaveAnnotation(t.Context(), a); !errors.Is(err, library.ErrAnnotationInvalid) {
		t.Fatal("invalid location saved", err)
	}
}
