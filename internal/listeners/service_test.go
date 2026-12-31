package listeners

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type memory struct {
	overview Overview
	saved    []Listener
	card     ListenerCard
}

func (m *memory) ListenerOverview(context.Context) (Overview, error) { return m.overview, nil }
func (m *memory) CreateListener(_ context.Context, l Listener) (Listener, error) {
	m.saved = append(m.saved, l)
	return l, nil
}
func (m *memory) UpdateListener(_ context.Context, l Listener) (Listener, error) {
	m.saved = append(m.saved, l)
	return l, nil
}
func (m *memory) DeleteListener(context.Context, int64) error { return nil }
func (m *memory) SaveListenerCard(_ context.Context, c ListenerCard) (ListenerCard, error) {
	m.card = c
	return c, nil
}

func lookup(ids ...string) Lookup {
	return func(context.Context) (func(string) bool, error) {
		return func(id string) bool { return strings.Contains(" "+strings.Join(ids, " ")+" ", " "+id+" ") }, nil
	}
}

func newMemory(t *testing.T) (*Service, *memory) {
	t.Helper()
	store := &memory{overview: Overview{Listeners: []Listener{{ID: 1, Name: "Ada"}}}}
	s, err := New(Options{Store: store, Cards: lookup("c1"), Players: lookup("p1", "p2")})
	if err != nil {
		t.Fatal(err)
	}
	return s, store
}

func TestProfilesAreCleanedAndChecked(t *testing.T) {
	s, store := newMemory(t)
	saved, err := s.Create(t.Context(), Listener{Name: "  Ada  ", Colour: "orange", Players: []string{"p2", "p1", "p2"}})
	if err != nil || saved.Name != "Ada" || strings.Join(saved.Players, ",") != "p1,p2" || len(store.saved) != 1 {
		t.Fatal(saved, err)
	}
	if none, err := s.Create(t.Context(), Listener{Name: "Bo"}); err != nil || none.Players == nil {
		t.Fatal("players must be an empty list", err)
	}
	for _, bad := range []Listener{
		{Name: ""}, {Name: "   "}, {Name: strings.Repeat("a", MaxNameLength+1)}, {Name: "a\nb"},
		{Name: "Ada", Colour: "#ff8800"}, {Name: "Ada", Colour: "Orange"}, {Name: "Ada", Players: []string{"p9"}},
	} {
		if _, err := s.Create(t.Context(), bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v accepted: %v", bad, err)
		}
	}
	if _, err := s.Update(t.Context(), Listener{ID: 1, Name: "Ada"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("update without a revision", err)
	}
	if long := strings.Repeat("é", MaxNameLength); true {
		if _, err := s.Create(t.Context(), Listener{Name: long}); err != nil {
			t.Fatal("names count characters, not bytes", err)
		}
	}
}

func TestCardsNeedTheLibraryAndKnownListeners(t *testing.T) {
	s, store := newMemory(t)
	saved, err := s.SaveCard(t.Context(), ListenerCard{CardID: "c1", Listeners: []int64{1, 1}, Stars: 5})
	if err != nil || len(saved.Listeners) != 1 || store.card.Stars != 5 {
		t.Fatal(saved, err)
	}
	if cleared, err := s.SaveCard(t.Context(), ListenerCard{CardID: "c1", Revision: 1}); err != nil || cleared.Listeners == nil {
		t.Fatal("cleared card must keep an empty list", err)
	}
	if _, err := s.SaveCard(t.Context(), ListenerCard{CardID: "c2"}); !errors.Is(err, ErrCard) {
		t.Fatal("card outside the library saved", err)
	}
	for _, bad := range []ListenerCard{{CardID: "c1", Stars: 6}, {CardID: "c1", Stars: -1}, {CardID: "c1", Listeners: []int64{2}}, {CardID: "../x"}, {CardID: "c1", Listeners: []int64{0}}} {
		if _, err := s.SaveCard(t.Context(), bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v accepted: %v", bad, err)
		}
	}
}
