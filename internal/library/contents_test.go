package library

import (
	"context"
	"errors"
	"kitandbard/internal/yoto"
	"testing"
	"time"
)

func TestContentsReadsOnlyLocalCurrentMembersAndRejectsAccountChange(t *testing.T) {
	version := uint64(0)
	repo := &memoryLibrary{snapshot: Snapshot{Cards: []yoto.LibraryCard{{ID: "A", Title: "Story"}}}}
	s, err := New(Options{Repository: repo, AccountVersion: func() uint64 { return version }, Now: func() time.Time { return time.Unix(86400, 0) }, Fetch: func(context.Context) ([]yoto.LibraryCard, error) { t.Fatal("search fetched provider"); return nil, nil }, LoadContents: func(_ context.Context, day int64) (ContentIndex, error) {
		if day != -2 {
			t.Fatal("unknown version day", day)
		}
		return ContentIndex{IndexedCards: 2, Titles: []ContentTitle{{CardID: "A", Title: "Moon", Chapter: 2}, {CardID: "Removed", Title: "Private", Chapter: 1}}}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	index, err := s.Contents(t.Context())
	if err != nil || index.TotalCards != 1 || index.IndexedCards != 1 || len(index.Titles) != 1 || index.Titles[0].CardID != "A" {
		t.Fatal("stale membership exposed", index, err)
	}
	s.opts.LoadContents = func(context.Context, int64) (ContentIndex, error) { version++; return index, nil }
	if _, err := s.Contents(t.Context()); !errors.Is(err, ErrAccountChanged) {
		t.Fatal("account change exposed cached titles", err)
	}
	index, err = s.Contents(t.Context())
	if err != nil || len(index.Titles) != 0 {
		t.Fatal("old account index remained visible", err)
	}
}
