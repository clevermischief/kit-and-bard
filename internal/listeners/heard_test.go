package listeners

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type heardMemory struct {
	entries []string
	ids     []int64
}

func (h *heardMemory) HeardBetween(context.Context, time.Time, time.Time) ([]Heard, error) {
	return []Heard{}, nil
}

func (h *heardMemory) SaveHeard(_ context.Context, entries []string, ids []int64, _ time.Time) error {
	h.entries, h.ids = entries, ids
	return nil
}

func TestSaveHeardChecksEntriesAndListeners(t *testing.T) {
	store := &memory{overview: Overview{Listeners: []Listener{{ID: 1, Name: "Ada"}, {ID: 2, Name: "Bo"}}}}
	heard := &heardMemory{}
	s, err := New(Options{Store: store, Cards: lookup(), Players: lookup(), Heard: heard})
	if err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(1)
	if err := s.SaveHeard(t.Context(), []string{"b", "a", "a"}, []int64{2, 1, 2}, now); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(heard.entries, []string{"a", "b"}) || !slices.Equal(heard.ids, []int64{1, 2}) {
		t.Fatalf("saved %v %v", heard.entries, heard.ids)
	}
	bad := [][2]any{
		{[]string{}, []int64{1}},
		{[]string{""}, []int64{1}},
		{[]string{strings.Repeat("x", 129)}, []int64{}},
		{[]string{"a"}, []int64{9}},
		{tooMany(), []int64{}},
	}
	for _, c := range bad {
		if err := s.SaveHeard(t.Context(), c[0].([]string), c[1].([]int64), now); !errors.Is(err, ErrInvalid) {
			t.Errorf("accepted %v %v: %v", len(c[0].([]string)), c[1], err)
		}
	}
	if _, err := s.HeardBetween(t.Context(), now, now); !errors.Is(err, ErrInvalid) {
		t.Fatal("empty range accepted")
	}
	if _, err := s.HeardBetween(t.Context(), now, now.Add(40*24*time.Hour)); !errors.Is(err, ErrInvalid) {
		t.Fatal("long range accepted")
	}
	without, _ := New(Options{Store: store, Cards: lookup(), Players: lookup()})
	if err := without.SaveHeard(t.Context(), []string{"a"}, nil, now); !errors.Is(err, ErrNoHeard) {
		t.Fatal(err)
	}
}

func tooMany() []string {
	ids := make([]string, MaxHeardEntries+1)
	for i := range ids {
		ids[i] = "e" + strconv.Itoa(i)
	}
	return ids
}
