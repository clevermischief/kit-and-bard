package storage

import (
	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
	"testing"
)

func TestContentIndexUsesCurrentVersionsAndPreservesOrdinals(t *testing.T) {
	t.Parallel()
	s, closeStore := colourStore(t, t.TempDir())
	defer closeStore()
	version := int64(7)
	a := yoto.LibraryCard{ID: "A", Title: "Story", Kind: "myo", ChangedAt: &version}
	b := yoto.LibraryCard{ID: "B", Title: "Another", Kind: "official"}
	snapshot := library.Snapshot{Cards: []yoto.LibraryCard{a, b}, SyncedAt: 1}
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	detail := yoto.CardDetail{Card: a, ContentsAvailable: true, Chapters: []yoto.CardChapter{
		{Title: "", Tracks: []yoto.CardTrack{{Title: ""}}},
		{Title: "Moon caf?", Tracks: []yoto.CardTrack{{Title: "Hidden path"}, {Title: "<script>literal</script>"}}},
	}}
	if err := s.SaveCardDetail(t.Context(), "A", version, detail); err != nil {
		t.Fatal(err)
	}
	detail.Card = b
	if err := s.SaveCardDetail(t.Context(), "B", -9, detail); err != nil {
		t.Fatal(err)
	}
	index, err := s.LoadLibraryContents(t.Context(), -10)
	if err != nil || index.IndexedCards != 1 || len(index.Titles) != 3 {
		t.Fatal("invalid current-version index", err, index)
	}
	for _, title := range index.Titles {
		if title.CardID != "A" || title.Chapter != 2 {
			t.Fatal("lost ordinal or leaked expired detail", title)
		}
	}
	if index.Titles[2].Track != 2 {
		t.Fatal("track order lost")
	}
	index, err = s.LoadLibraryContents(t.Context(), -9)
	if err != nil || index.IndexedCards != 2 || len(index.Titles) != 6 {
		t.Fatal("unknown-version current day omitted", err)
	}
	assertChangedContentsExcluded(t, s, snapshot)
}

func assertChangedContentsExcluded(t *testing.T, s *Store, snapshot library.Snapshot) {
	t.Helper()
	changed := int64(8)
	snapshot.Cards[0].ChangedAt = &changed
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	index, err := s.LoadLibraryContents(t.Context(), -10)
	if err != nil || len(index.Titles) != 0 || index.IndexedCards != 0 {
		t.Fatal("changed card used stale searchable titles", err)
	}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{Cards: []yoto.LibraryCard{}, SyncedAt: 2}); err != nil {
		t.Fatal(err)
	}
	index, err = s.LoadLibraryContents(t.Context(), -9)
	if err != nil || len(index.Titles) != 0 {
		t.Fatal("removed cards remained searchable", err)
	}
}
