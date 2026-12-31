package storage

import (
	"errors"
	"testing"

	"kitandbard/internal/listeners"
)

func TestListenersRoundTripWithRevisionsAndCascade(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	ada, err := s.CreateListener(ctx, listeners.Listener{Name: "Ada", Colour: "orange", Players: []string{"p1", "p2"}})
	if err != nil || ada.ID == 0 || ada.Revision != 1 {
		t.Fatal(ada, err)
	}
	bo, err := s.CreateListener(ctx, listeners.Listener{Name: "Bo", Players: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	ada.Name, ada.Players = "Ada L", []string{"p2"}
	if ada, err = s.UpdateListener(ctx, ada); err != nil || ada.Revision != 2 {
		t.Fatal(ada, err)
	}
	if _, err := s.UpdateListener(ctx, listeners.Listener{ID: ada.ID, Name: "x", Revision: 1}); !errors.Is(err, listeners.ErrConflict) {
		t.Fatal("stale revision saved", err)
	}
	if _, err := s.UpdateListener(ctx, listeners.Listener{ID: 999, Name: "x", Revision: 1}); !errors.Is(err, listeners.ErrNotFound) {
		t.Fatal(err)
	}
	assertListenerCards(t, s, ada, bo)
}

func assertListenerCards(t *testing.T, s *Store, ada, bo listeners.Listener) {
	t.Helper()
	ctx := t.Context()

	card, err := s.SaveListenerCard(ctx, listeners.ListenerCard{CardID: "c1", Listeners: []int64{ada.ID, bo.ID}, Stars: 4})
	if err != nil || card.Revision != 1 {
		t.Fatal(card, err)
	}
	if _, err := s.SaveListenerCard(ctx, listeners.ListenerCard{CardID: "c1", Stars: 1}); !errors.Is(err, listeners.ErrConflict) {
		t.Fatal("stale card saved", err)
	}
	if _, err := s.SaveListenerCard(ctx, listeners.ListenerCard{CardID: "c2", Listeners: []int64{999}}); !errors.Is(err, listeners.ErrInvalid) {
		t.Fatal("unknown listener saved", err)
	}
	if _, err := s.SaveListenerCard(ctx, listeners.ListenerCard{CardID: "c3", Stars: 2}); err != nil {
		t.Fatal(err)
	}

	// Deleting a profile removes only its favourites.
	if err := s.DeleteListener(ctx, bo.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteListener(ctx, bo.ID); !errors.Is(err, listeners.ErrNotFound) {
		t.Fatal(err)
	}
	assertListenerOverview(t, s, ada)
}

func assertListenerOverview(t *testing.T, s *Store, ada listeners.Listener) {
	t.Helper()
	overview, err := s.ListenerOverview(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Listeners) != 1 || overview.Listeners[0].Name != "Ada L" || len(overview.Listeners[0].Players) != 1 || overview.Listeners[0].Players[0] != "p2" {
		t.Fatalf("profiles %+v", overview.Listeners)
	}
	if len(overview.Cards) != 2 || overview.Cards[0].CardID != "c1" || overview.Cards[0].Stars != 4 || len(overview.Cards[0].Listeners) != 1 ||
		overview.Cards[0].Listeners[0] != ada.ID || overview.Cards[1].CardID != "c3" || len(overview.Cards[1].Listeners) != 0 {
		t.Fatalf("cards %+v", overview.Cards)
	}
}

func TestListenerLimits(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	var first listeners.Listener
	for i := range listeners.MaxProfiles {
		p, err := s.CreateListener(ctx, listeners.Listener{Name: "L", Players: []string{}})
		if err != nil {
			t.Fatal(i, err)
		}
		if i == 0 {
			first = p
		}
	}
	if _, err := s.CreateListener(ctx, listeners.Listener{Name: "L", Players: []string{}}); !errors.Is(err, listeners.ErrTooMany) {
		t.Fatal(err)
	}
	for i := range listeners.MaxFavourites {
		id := "card" + string(rune('a'+i/26/26%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i%26))
		if _, err := s.SaveListenerCard(ctx, listeners.ListenerCard{CardID: id, Listeners: []int64{first.ID}}); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := s.SaveListenerCard(ctx, listeners.ListenerCard{CardID: "one-more", Listeners: []int64{first.ID}}); !errors.Is(err, listeners.ErrFull) {
		t.Fatal(err)
	}
}
