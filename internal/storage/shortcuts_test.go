package storage

import (
	"errors"
	"fmt"
	"testing"

	"kitandbard/internal/history"
	"kitandbard/internal/library"
	"kitandbard/internal/listeners"
	"kitandbard/internal/players"
	"kitandbard/internal/shortcuts"
	"kitandbard/internal/yoto"
)

func shortcutStore(t *testing.T) *Store {
	t.Helper()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a"), savedPlayer("b")}); err != nil {
		t.Fatal(err)
	}
	cards := []yoto.LibraryCard{{ID: "A", Title: "Alpha", Kind: "official"}, {ID: "B", Title: "Beta", Kind: "myo"}, {ID: "C", Title: "Archived", Kind: "other"}}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{Cards: cards, SyncedAt: 1}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"A", "C"} {
		location := "library"
		if id == "C" {
			location = "archived"
		}
		if _, err := s.SaveAnnotation(t.Context(), library.Annotation{CardID: id, Visibility: location, Pinned: true}); err != nil {
			t.Fatal(err)
		}
	}
	var entries []history.Entry
	for i, id := range []string{"A", "B", "A", "C", "Removed"} {
		at := int64(i+1) * 1000
		entries = append(entries, history.Entry{ID: fmt.Sprint(i), PlayerID: "a", CardID: id, StartedAt: at, EndedAt: at})
	}
	if err := s.SaveHistory(t.Context(), entries, 0); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestShortcutsUseDistinctPlayerHistoryAndHouseholdPins(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	a, err := cardReader(s).Shortcuts(t.Context(), "a", nil)
	if err != nil || len(a.Pinned) != 1 || len(a.Recent) != 2 {
		t.Fatal(a, err)
	}
	if a.Pinned[0].ID != "A" || a.Recent[0].ID != "A" || a.Recent[0].ObservedAt != 3000 || a.Recent[1].ID != "B" {
		t.Fatal(a)
	}
	b, err := cardReader(s).Shortcuts(t.Context(), "b", nil)
	if err != nil || len(b.Pinned) != 1 || len(b.Recent) != 0 {
		t.Fatal("history crossed players", b, err)
	}
	if _, err := cardReader(s).Shortcuts(t.Context(), "unknown", nil); !errors.Is(err, shortcuts.ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestShortcutsRecheckArchiveUnpinMembershipAndPlayerVisibility(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	for _, tc := range []struct {
		player, card string
		allowed      bool
	}{
		{"a", "A", true}, {"a", "B", true}, {"a", "C", false}, {"a", "Removed", false},
		{"b", "A", true}, {"b", "B", false}, {"unknown", "A", false},
	} {
		assertShortcutAvailable(t, s, tc.player, tc.card, tc.allowed)
	}
	if _, err := s.SaveAnnotation(t.Context(), library.Annotation{CardID: "A", Revision: 1, Visibility: "archived", Pinned: true}); err != nil {
		t.Fatal(err)
	}
	assertShortcutAvailable(t, s, "a", "A", false)
	if _, err := s.SaveAnnotation(t.Context(), library.Annotation{CardID: "A", Revision: 2, Visibility: "library", Pinned: false}); err != nil {
		t.Fatal(err)
	}
	assertShortcutAvailable(t, s, "b", "A", false)
	assertShortcutAvailable(t, s, "a", "A", true) // Still eligible from this player's history.
	change := players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Hidden: true}, {ID: "b"}}}
	if _, err := s.PutPlayerPreferences(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	if _, err := cardReader(s).Shortcuts(t.Context(), "a", nil); !errors.Is(err, shortcuts.ErrUnavailable) {
		t.Fatal("hidden player exposed", err)
	}
	assertShortcutAvailable(t, s, "a", "B", false)
}

func assertShortcutAvailable(t *testing.T, s *Store, player, card string, want bool) {
	t.Helper()
	got, err := cardReader(s).ShortcutAvailable(t.Context(), shortcuts.Target{PlayerID: player, CardID: card})
	if err != nil || got != want {
		t.Fatal(player, card, got, want, err)
	}
}

func TestShortcutListsHaveDeterministicLimits(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	cards := make([]yoto.LibraryCard, 30)
	for i := range cards {
		cards[i] = yoto.LibraryCard{ID: fmt.Sprintf("Card%02d", i), Title: "Same title", Kind: "myo"}
	}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{Cards: cards, SyncedAt: 2}); err != nil {
		t.Fatal(err)
	}
	var entries []history.Entry
	for _, c := range cards {
		if _, err := s.SaveAnnotation(t.Context(), library.Annotation{CardID: c.ID, Visibility: "library", Pinned: true}); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, history.Entry{ID: c.ID, PlayerID: "a", CardID: c.ID, StartedAt: 1000, EndedAt: 2000})
	}
	if err := s.SaveHistory(t.Context(), entries, 0); err != nil {
		t.Fatal(err)
	}
	result, err := cardReader(s).Shortcuts(t.Context(), "a", nil)
	if err != nil || len(result.Pinned) != shortcuts.Limit || len(result.Recent) != shortcuts.Limit {
		t.Fatal(result, err)
	}
	if result.Pinned[0].ID != "Card00" || result.Recent[23].ID != "Card23" {
		t.Fatal("tie ordering changed", result)
	}
	assertShortcutVisibility(t, s, cards[6:])
}

func assertShortcutVisibility(t *testing.T, s *Store, cards []yoto.LibraryCard) {
	t.Helper()
	// Check both layouts with the first six cards held. Their timestamps tie for newest.
	shelf := library.ShelfIDs(cards)
	for _, reader := range []*PlayerCards{cardReader(s), separateCardStores(t, s)} {
		visible, err := reader.Shortcuts(t.Context(), "a", shelf)
		if err != nil || len(visible.Pinned) != 24 || len(visible.Recent) != 24 || visible.Pinned[0].ID != "Card06" || visible.Recent[0].ID != "Card06" {
			t.Fatal(visible, err)
		}
		none, err := reader.Shortcuts(t.Context(), "a", []string{})
		if err != nil || len(none.Pinned)+len(none.Recent) != 0 {
			t.Fatal("empty visibility exposed cards", none, err)
		}
	}

}

func TestShortcutFavouritesIncludeLinkedListeners(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	ctx := t.Context()
	ada, err := s.CreateListener(ctx, listeners.Listener{Name: "Ada", Players: []string{"b"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"B", "C"} { // C is archived and stays out
		if _, err := s.SaveListenerCard(ctx, listeners.ListenerCard{CardID: id, Listeners: []int64{ada.ID}}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := cardReader(s).Shortcuts(ctx, "b", nil)
	if err != nil || len(b.Pinned) != 2 || b.Pinned[0].ID != "B" || b.Pinned[1].ID != "A" {
		t.Fatal("linked listener's favourites missing", b, err)
	}
	a, err := cardReader(s).Shortcuts(ctx, "a", nil)
	if err != nil || len(a.Pinned) != 1 {
		t.Fatal("favourites crossed to an unlinked player", a, err)
	}
	// Player b never played B: only Ada's favourite lets Quick-Launch start it there.
	if allowed, err := cardReader(s).ShortcutAvailable(ctx, shortcuts.Target{PlayerID: "b", CardID: "B"}); err != nil || !allowed {
		t.Fatal("linked listener's favourite not playable", allowed, err)
	}
}
