package library

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestDetailSelectionsAreMembershipVersionAndExpiryBounded(t *testing.T) {
	at := time.Unix(1800000000, 0)
	var version atomic.Uint64
	var reads int
	repo := &memoryLibrary{snapshot: Snapshot{SyncedAt: 1, Cards: []yoto.LibraryCard{{ID: "CardA", Title: "Story", Kind: "official"}}}}
	s, err := New(Options{Repository: repo, AccountVersion: version.Load, Now: func() time.Time { return at },
		Fetch: func(context.Context) ([]yoto.LibraryCard, error) { return []yoto.LibraryCard{}, nil },
		FetchDetail: func(context.Context, string) (yoto.CardDetail, error) {
			reads++
			return yoto.CardDetail{Card: repo.snapshot.Cards[0], ContentsAvailable: true, Chapters: []yoto.CardChapter{{Key: "chapter-random", Tracks: []yoto.CardTrack{{Key: "track-random"}}}}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Detail(t.Context(), "Missing"); !errors.Is(err, ErrCardMissing) || reads != 0 {
		t.Fatal("foreign card contacted provider")
	}
	detail, err := s.Detail(t.Context(), "CardA")
	if err != nil || len(detail.Revision) != 64 {
		t.Fatal(err)
	}
	selection := yoto.CardSelection{CardID: "CardA", ChapterKey: "chapter-random", TrackKey: "track-random", Revision: detail.Revision}
	if err := s.ValidateSelection(t.Context(), selection); err != nil {
		t.Fatal("valid metadata selection rejected", err)
	}
	detail.Chapters[0].Tracks[0].Key = "caller-mutated"
	cached, err := s.Detail(t.Context(), "CardA")
	if err != nil || reads != 1 || cached.Chapters[0].Tracks[0].Key != "track-random" {
		t.Fatal("cache alias or unnecessary read")
	}
	assertInvalidSelections(t, s, detail.Revision)
	if !s.AllowStart(yoto.CardSelection{CardID: "CardA", Revision: detail.Revision}) {
		t.Fatal("whole card rejected")
	}
	at = at.Add(5 * time.Minute)
	if s.AllowStart(selection) {
		t.Fatal("expired selection accepted")
	}
	if _, err := s.Detail(t.Context(), "CardA"); err != nil {
		t.Fatal(err)
	}
	version.Add(1)
	if s.AllowStart(selection) {
		t.Fatal("old account selection accepted")
	}
}

func assertInvalidSelections(t *testing.T, s *Service, revision string) {
	t.Helper()
	for _, change := range []yoto.CardSelection{
		{CardID: "CardA", ChapterKey: "chapter-random", Revision: revision},
		{CardID: "CardA", ChapterKey: "chapter-random", TrackKey: "wrong", Revision: revision},
		{CardID: "CardA", TrackKey: "track-random", Revision: revision},
		{CardID: "CardA", Revision: "old"},
	} {
		if s.AllowStart(change) {
			t.Fatal("unverified selection accepted")
		}
	}
}

func TestSyncInvalidatesSelectionsAndForbiddenContentsAllowOnlyWholeCard(t *testing.T) {
	repo := &memoryLibrary{snapshot: Snapshot{SyncedAt: 1, Cards: []yoto.LibraryCard{{ID: "CardA", Title: "Story", Kind: "official"}}}}
	s, err := New(Options{Repository: repo, AccountVersion: func() uint64 { return 0 }, Now: func() time.Time { return time.Unix(1800000000, 0) },
		Fetch:       func(context.Context) ([]yoto.LibraryCard, error) { return []yoto.LibraryCard{}, nil },
		FetchDetail: func(context.Context, string) (yoto.CardDetail, error) { return yoto.CardDetail{}, yoto.ErrScopeMissing },
	})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := s.Detail(t.Context(), "CardA")
	if err != nil || detail.ContentsAvailable {
		t.Fatal("unavailable chapters invented")
	}
	selection := yoto.CardSelection{CardID: "CardA", Revision: detail.Revision}
	if !s.AllowStart(selection) {
		t.Fatal("known library card blocked by contents permission")
	}
	if _, err := s.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.AllowStart(selection) {
		t.Fatal("removed card remained dispatchable")
	}
}
