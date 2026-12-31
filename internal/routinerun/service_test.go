package routinerun

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/routines"
)

func (f *fakeStore) CreateRoutine(_ context.Context, def routines.Definition, now time.Time) (routines.Routine, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rt := routines.Routine{ID: int64(len(f.routines) + 1), Revision: 1, UpdatedAt: now, Definition: def}
	f.routines = append(f.routines, rt)
	return rt, nil
}

func (f *fakeStore) UpdateRoutine(_ context.Context, r routines.Routine, now time.Time) (routines.Routine, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, rt := range f.routines {
		if rt.ID == r.ID {
			if rt.Revision != r.Revision {
				return routines.Routine{}, routines.ErrConflict
			}
			r.Revision, r.UpdatedAt = r.Revision+1, now
			f.routines[i] = r
			return r, nil
		}
	}
	return routines.Routine{}, routines.ErrNotFound
}

func (f *fakeStore) DeleteRoutine(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, rt := range f.routines {
		if rt.ID == id {
			f.routines = append(f.routines[:i], f.routines[i+1:]...)
			return nil
		}
	}
	return routines.ErrNotFound
}

func (f *fakeStore) RoutineRuns(_ context.Context, query routines.RunQuery) ([]routines.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []routines.Record
	for id := f.nextID; id >= 1; id-- {
		if record, ok := f.runs[id]; ok && (query.Player == "" || record.Run.PlayerID == query.Player) && !record.Run.StartedAt.Before(query.Since) {
			out = append(out, record)
		}
	}
	return out, nil
}

func lookup(ids ...string) Lookup {
	return func(context.Context) (func(string) bool, error) {
		return func(id string) bool {
			for _, known := range ids {
				if id == known {
					return true
				}
			}
			return false
		}, nil
	}
}

func newService(t *testing.T, h *harness) *Service {
	t.Helper()
	s, err := NewService(ServiceOptions{Definitions: h.store, Runs: h.store, Runner: h.r, Cards: lookup("c1"), Players: lookup("p1"),
		Now: func() time.Time { return h.now }, Location: func() *time.Location { return time.UTC }})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestServiceValidatesAgainstLibraryAndPlayers(t *testing.T) {
	h := newHarness(t)
	s := newService(t, h)
	def := routines.Definition{Name: " Bed ", Enabled: true, Times: []string{"20:00"}, Players: []string{"p1"},
		Steps: []routines.Step{{Type: routines.StepPlay, CardID: "c1"}}}
	saved, err := s.Create(t.Context(), def)
	if err != nil || saved.Name != "Bed" || saved.Days != "1111111" {
		t.Fatalf("create %+v %v", saved, err)
	}
	select {
	case <-h.r.changed:
	default:
		t.Fatal("runner not told to reload")
	}
	var invalid *routines.ValidationError
	def.Steps[0].CardID = "c9"
	if _, err := s.Create(t.Context(), def); !errors.As(err, &invalid) || invalid.Field != "card" {
		t.Fatalf("unknown card: %v", err)
	}
	def.Steps = []routines.Step{{Type: routines.StepRoutine, RoutineID: saved.ID}}
	saved.Definition = def
	if _, err := s.Update(t.Context(), saved); !errors.As(err, &invalid) || invalid.Field != "routine" {
		t.Fatalf("routine running itself: %v", err)
	}
	other, err := s.Create(t.Context(), def)
	if err != nil {
		t.Fatalf("routine running another: %v", err)
	}
	if err := s.Delete(t.Context(), other.ID); err != nil {
		t.Fatal(err)
	}
	for range MaxRoutines {
		h.store.routines = append(h.store.routines, routines.Routine{})
	}
	if _, err := s.Create(t.Context(), def); !errors.Is(err, ErrTooMany) {
		t.Fatalf("too many: %v", err)
	}
}

func TestServiceTodayAndSkippingAStartTime(t *testing.T) {
	bed := routine(1, routines.Step{Type: routines.StepStop})
	bed.Times = []string{"19:30", "20:30"}
	h := newHarness(t, bed)
	h.player("p1", nil)
	s := newService(t, h)
	if err := h.r.start(t.Context()); err != nil { // 19:30 starts and ends at once
		t.Fatal(err)
	}
	if rep := h.r.handle(t.Context(), request{kind: "skip_slot", routineID: 1, player: "p1", slot: "2026-10-30 20:30"}); rep.err != nil {
		t.Fatal(rep.err)
	}
	today, err := s.Today(t.Context(), "p1")
	if err != nil || len(today) != 2 || today[0].Status != string(routines.StatusDone) || today[1].Status != string(routines.StatusSkipped) {
		t.Fatalf("today %+v %v", today, err)
	}
	h.now = h.now.Add(time.Hour) // 20:30 is due now but was skipped
	h.r.tick(t.Context())
	h.quiet()
	for slot, want := range map[string]error{"2026-10-30 20:30": routines.ErrClaimed, "2026-10-30 21:00": ErrNotAssigned} {
		if rep := h.r.handle(t.Context(), request{kind: "skip_slot", routineID: 1, player: "p1", slot: slot}); !errors.Is(rep.err, want) {
			t.Fatalf("%s: %v", slot, rep.err)
		}
	}
	h.now = h.now.Add(2 * time.Hour)
	if rep := h.r.handle(t.Context(), request{kind: "skip_slot", routineID: 1, player: "p1", slot: "2026-10-30 19:30"}); !errors.Is(rep.err, routines.ErrClaimed) {
		t.Fatalf("missed slot: %v", rep.err)
	}
}
