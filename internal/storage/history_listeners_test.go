package storage

import (
	"errors"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
)

func TestHeardRoundTripAndCascades(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	ada, err := s.CreateListener(ctx, listeners.Listener{Name: "Ada", Players: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	bo, err := s.CreateListener(ctx, listeners.Listener{Name: "Bo", Players: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	entries := []history.Entry{{ID: "e1", PlayerID: "p", CardID: "c", StartedAt: 1000, EndedAt: 1500}, {ID: "e2", PlayerID: "p", CardID: "c", StartedAt: 2000, EndedAt: 2500}}
	if err := s.SaveHistory(ctx, entries, 0); err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(9000)
	if err := s.SaveHeard(ctx, []string{"e1", "e2"}, []int64{ada.ID, bo.ID}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHeard(ctx, []string{"e2"}, []int64{}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHeard(ctx, []string{"e1", "missing"}, []int64{}, now); !errors.Is(err, listeners.ErrNotFound) {
		t.Fatal("unknown entry saved", err)
	}
	heard := readHeard(t, s)
	if len(heard) != 2 || !slices.Equal(heard[0].Listeners, []int64{ada.ID, bo.ID}) || len(heard[1].Listeners) != 0 {
		t.Fatalf("heard %+v (a failed save must change nothing)", heard)
	}
	if err := s.DeleteListener(ctx, bo.ID); err != nil {
		t.Fatal(err)
	}
	if heard = readHeard(t, s); !slices.Equal(heard[0].Listeners, []int64{ada.ID}) {
		t.Fatalf("deleted profile kept: %+v", heard)
	}
	if err := s.SaveHistory(ctx, nil, 1800); err != nil { // prune entries that ended before 1800
		t.Fatal(err)
	}
	if heard = readHeard(t, s); len(heard) != 1 || heard[0].EntryID != "e2" {
		t.Fatalf("pruned entry kept: %+v", heard)
	}
}

func readHeard(t *testing.T, s *Store) []listeners.Heard {
	t.Helper()
	heard, err := s.HeardBetween(t.Context(), time.UnixMilli(0), time.UnixMilli(5000))
	if err != nil {
		t.Fatal(err)
	}
	return heard
}

func TestClaimHeardFillsOnlyUnansweredEntries(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	ada, err := s.CreateListener(ctx, listeners.Listener{Name: "Ada", Players: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	bo, err := s.CreateListener(ctx, listeners.Listener{Name: "Bo", Players: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	entries := []history.Entry{{ID: "e1", PlayerID: "p", CardID: "c", StartedAt: 1000, EndedAt: 1500},
		{ID: "e2", PlayerID: "p", CardID: "c", StartedAt: 2000, EndedAt: 2500}, {ID: "e3", PlayerID: "p", CardID: "c", StartedAt: 3000, EndedAt: 3500}}
	if err := s.SaveHistory(ctx, entries, 0); err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(9000)
	if err := s.SaveHeard(ctx, []string{"e2"}, []int64{}, now); err != nil { // a parent said "nobody we know"
		t.Fatal(err)
	}
	claims := []history.HeardClaim{{EntryID: "e1", Listener: ada.ID}, {EntryID: "e2", Listener: ada.ID}, {EntryID: "e3", Listener: 999}, {EntryID: "missing", Listener: ada.ID}}
	if err := s.ClaimHeard(ctx, claims, now); err != nil {
		t.Fatal(err)
	}
	// A second flush of the same entries, and a different child, change nothing.
	if err := s.ClaimHeard(ctx, []history.HeardClaim{{EntryID: "e1", Listener: bo.ID}}, now); err != nil {
		t.Fatal(err)
	}
	heard := readHeard(t, s)
	if len(heard) != 2 || heard[0].EntryID != "e1" || !slices.Equal(heard[0].Listeners, []int64{ada.ID}) || heard[1].EntryID != "e2" || len(heard[1].Listeners) != 0 {
		t.Fatalf("heard %+v", heard)
	}
}
