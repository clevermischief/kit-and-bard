package storage

import (
	"errors"
	"sync"
	"testing"

	"kitandbard/internal/relationships"
	"kitandbard/internal/yoto"
)

func TestSeriesReadsOnlyCurrentVersionMetadataAndLocalOverrideWins(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	snapshot := relationshipLibrary()
	version := int64(1000)
	snapshot.Cards[0].ChangedAt = &version
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	detail := yoto.CardDetail{Card: snapshot.Cards[0], Metadata: []yoto.CardAttribute{{Key: "seriesorder", Value: "1"}}}
	if err := s.SaveCardDetail(t.Context(), "A", 1000, detail); err != nil {
		t.Fatal(err)
	}
	v, err := s.Relationships(t.Context(), "A", -1)
	if err != nil || v.Position == nil || *v.Position != 1 {
		t.Fatal(v, err)
	}
	newVersion := int64(2000)
	snapshot.Cards[0].ChangedAt = &newVersion
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	v, err = s.Relationships(t.Context(), "A", -1)
	if err != nil || v.Position != nil || len(v.Previous)+len(v.Next) != 0 {
		t.Fatal("stale metadata used", v, err)
	}
	local := int64(3)
	v = relationshipChange(t, s, relationships.RelationshipChange{CardID: "A", Action: "series", Setting: relationships.SeriesSetting{Mode: "local", Title: "Family", Position: &local}})
	if v.SeriesTitle != "Family" || v.Position == nil || *v.Position != 3 {
		t.Fatal(v)
	}
	v = relationshipChange(t, s, relationships.RelationshipChange{CardID: "A", Action: "series", Setting: relationships.SeriesSetting{Mode: "none"}})
	if v.SeriesTitle != "" {
		t.Fatal(v)
	}
}

func TestConcurrentRelationshipChangesHaveOneWinner(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SaveLibrary(t.Context(), relationshipLibrary()); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for _, target := range []string{"B", "C"} {
		workers.Go(func() {
			_, err := s.ChangeRelationships(t.Context(), relationships.RelationshipChange{CardID: "A", Action: "link", TargetID: target}, -1)
			results <- err
		})
	}
	workers.Wait()
	close(results)
	wins, conflicts := 0, 0
	for err := range results {
		if err == nil {
			wins++
		} else if errors.Is(err, relationships.ErrConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal(wins, conflicts)
	}
}

func TestOversizedVersionJoinRollsBackRevisionAndMembers(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SaveLibrary(t.Context(), relationshipLibrary()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "version_group_limit.sql")); err != nil {
		t.Fatal(err)
	}
	_, err := s.ChangeRelationships(t.Context(), relationships.RelationshipChange{CardID: "A", Action: "link", TargetID: "B"}, -1)
	if !errors.Is(err, relationships.ErrInvalid) {
		t.Fatal(err)
	}
	v, err := s.Relationships(t.Context(), "A", -1)
	if err != nil || v.Revision != 0 || len(v.Versions) != 0 {
		t.Fatal(v, err)
	}
	v, err = s.ChangeRelationships(t.Context(), relationships.RelationshipChange{CardID: "C", Action: "link", TargetID: "D"}, -1)
	if err != nil || v.Revision != 1 || len(v.Versions) != 1 {
		t.Fatal(v, err)
	}
}
