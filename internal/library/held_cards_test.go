package library

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

// The card scanner is given the embargoed cards: only those the embargo is
// hiding, only while the household switch is on, and never across an account change.
func TestHeldCardsAreOnlyTheOnesTheEmbargoHides(t *testing.T) {
	repo := &memoryLibrary{snapshot: Snapshot{
		SyncedAt:          1,
		QuarantineEnabled: true,
		Cards:             []yoto.LibraryCard{{ID: "Seen", Title: "Invented story", Kind: "official"}, {ID: "Held", Title: "Invented surprise", Kind: "official"}},
		Gifts:             map[string]GiftMembership{"Seen": {FirstSeen: 1}, "Held": {FirstSeen: 2, Held: true}},
	}}
	var version uint64
	s, err := New(Options{
		Repository:     repo,
		Fetch:          func(context.Context) ([]yoto.LibraryCard, error) { return nil, nil },
		Ready:          func(context.Context) bool { return true },
		Now:            func() time.Time { return time.Unix(200, 0) },
		AccountVersion: func() uint64 { return version },
		Quarantine:     &giftPlayStore{},
	})
	if err != nil {
		t.Fatal(err)
	}
	held, err := s.HeldCards(t.Context())
	if err != nil || len(held) != 1 || held[0].ID != "Held" || held[0].Title != "Invented surprise" {
		t.Fatalf("held cards: %v %v", held, err)
	}
	repo.mu.Lock()
	repo.snapshot.QuarantineEnabled = false
	repo.mu.Unlock()
	if held, err := s.HeldCards(t.Context()); err != nil || len(held) != 0 {
		t.Fatalf("the switch is off, so nothing is hidden: %v %v", held, err)
	}
	version++
	if _, err := s.HeldCards(t.Context()); !errors.Is(err, ErrAccountChanged) {
		t.Fatalf("another account's cards were offered: %v", err)
	}
}
