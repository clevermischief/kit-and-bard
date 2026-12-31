package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/relationships"
	"kitandbard/internal/yoto"
)

func relationshipLibrary() library.Snapshot {
	return library.Snapshot{SyncedAt: 1800000000000, Cards: []yoto.LibraryCard{
		{ID: "A", Title: "Book one", Kind: "official", Series: "Stories"},
		{ID: "B", Title: "Family book one", Kind: "myo"},
		{ID: "C", Title: "Book two", Kind: "official", Series: "Stories"},
		{ID: "D", Title: "Family book two", Kind: "myo"},
	}}
}

func relationshipChange(t *testing.T, s *Store, c relationships.RelationshipChange) relationships.RelationshipView {
	t.Helper()
	v, err := s.Relationships(t.Context(), c.CardID, -1)
	if err != nil {
		t.Fatal(err)
	}
	c.Revision = v.Revision
	v, err = s.ChangeRelationships(t.Context(), c, -1)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVersionGroupsMergeAndUnlinkWithoutChangingSeriesOrAnnotations(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SaveLibrary(t.Context(), relationshipLibrary()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAnnotation(t.Context(), library.Annotation{CardID: "B", Visibility: "archived", Notes: "Personal note", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"A", "B"}, {"C", "D"}, {"B", "D"}} {
		relationshipChange(t, s, relationships.RelationshipChange{CardID: pair[0], Action: "link", TargetID: pair[1]})
	}
	v, err := s.Relationships(t.Context(), "A", -1)
	if err != nil || len(v.Versions) != 3 || len(v.Series) != 2 {
		t.Fatal(v, err)
	}
	if !v.Versions[1].Archived { // Title ordering: Book two, Family book one, Family book two.
		t.Fatal("archive status lost", v.Versions)
	}
	old := v.Revision
	v = relationshipChange(t, s, relationships.RelationshipChange{CardID: "B", Action: "unlink"})
	if len(v.Versions) != 0 {
		t.Fatal(v)
	}
	v, err = s.Relationships(t.Context(), "A", -1)
	if err != nil || len(v.Versions) != 2 {
		t.Fatal(v, err)
	}
	_, err = s.ChangeRelationships(t.Context(), relationships.RelationshipChange{CardID: "A", Action: "unlink", Revision: old}, -1)
	if !errors.Is(err, relationships.ErrConflict) {
		t.Fatal(err)
	}
	assertVersionAnnotationPreserved(t, s)
}

func assertVersionAnnotationPreserved(t *testing.T, s *Store) {
	t.Helper()
	a, err := s.Annotation(t.Context(), "B")
	if err != nil || a.Notes != "Personal note" || !a.Pinned || a.Visibility != "archived" {
		t.Fatal(a, err)
	}
}

func TestLocalSeriesAndVersionsSurviveSyncRemovalAndReopen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	if err := s.SaveLibrary(t.Context(), relationshipLibrary()); err != nil {
		t.Fatal(err)
	}
	position := int64(1)
	relationshipChange(t, s, relationships.RelationshipChange{CardID: "B", Action: "series", Setting: relationships.SeriesSetting{Mode: "local", Title: "Stories", Position: &position}})
	relationshipChange(t, s, relationships.RelationshipChange{CardID: "A", Action: "link", TargetID: "B"})
	snapshot := relationshipLibrary()
	snapshot.Cards = snapshot.Cards[:1]
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	v, err := s.Relationships(t.Context(), "A", -1)
	if err != nil || len(v.Versions) != 0 {
		t.Fatal(v, err)
	}
	if _, err := s.Relationships(t.Context(), "B", -1); !errors.Is(err, relationships.ErrMissing) {
		t.Fatal(err)
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	s, err = Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveLibrary(t.Context(), relationshipLibrary()); err != nil {
		t.Fatal(err)
	}
	v, err = s.Relationships(t.Context(), "B", -1)
	if err != nil || len(v.Versions) != 1 || v.SeriesTitle != "Stories" || v.Position == nil || *v.Position != 1 {
		t.Fatal(v, err)
	}
}

func TestRelationshipMigrationPreservesSchemaThirteen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:13], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	v, err := s.Relationships(t.Context(), "CardA", -1)
	if err != nil || v.Revision != 0 || v.Setting.Mode != "provider" || len(v.Versions) != 0 {
		t.Fatal(v, err)
	}
}
