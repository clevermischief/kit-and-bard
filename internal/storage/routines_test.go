package storage

import (
	"errors"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/routines"
)

func bedtime(players ...string) routines.Definition {
	return routines.Definition{Name: "Bedtime", Enabled: true, Days: "1111100", Times: []string{"19:30"}, Players: players,
		Steps: []routines.Step{{Type: routines.StepVolume, Level: 6}, {Type: routines.StepPlay, CardID: "c1", Wait: true}}}
}

func TestRoutinesRoundTripWithRevisions(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	now := time.UnixMilli(1800000000000)
	created, err := s.CreateRoutine(t.Context(), bedtime("p2", "p1"), now)
	if err != nil || created.Revision != 1 {
		t.Fatalf("create: %+v %v", created, err)
	}
	got, err := s.Routine(t.Context(), created.ID)
	if err != nil || got.Name != "Bedtime" || !got.Enabled || got.Days != "1111100" || !slices.Equal(got.Players, []string{"p1", "p2"}) ||
		len(got.Steps) != 2 || got.Steps[1].CardID != "c1" || !got.UpdatedAt.Equal(now) {
		t.Fatalf("read back: %+v %v", got, err)
	}
	assertRoutineUpdates(t, s, got, now)
}

func assertRoutineUpdates(t *testing.T, s *Store, got routines.Routine, now time.Time) {
	t.Helper()
	got.Players, got.Enabled = []string{"p3"}, false
	saved, err := s.UpdateRoutine(t.Context(), got, now.Add(time.Minute))
	if err != nil || saved.Revision != 2 {
		t.Fatalf("update: %+v %v", saved, err)
	}
	if _, err := s.UpdateRoutine(t.Context(), got, now); !errors.Is(err, routines.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	all, err := s.Routines(t.Context())
	if err != nil || len(all) != 1 || all[0].Enabled || !slices.Equal(all[0].Players, []string{"p3"}) || all[0].Revision != 2 {
		t.Fatalf("list: %+v %v", all, err)
	}
	missing := got
	missing.ID = 999
	if _, err := s.UpdateRoutine(t.Context(), missing, now); !errors.Is(err, routines.ErrNotFound) {
		t.Fatalf("missing update: %v", err)
	}
	if _, err := s.Routine(t.Context(), 999); !errors.Is(err, routines.ErrNotFound) {
		t.Fatalf("missing read: %v", err)
	}
}

func TestDeleteRoutineRefusesOneAnotherRuns(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	now := time.UnixMilli(1800000000000)
	target, err := s.CreateRoutine(t.Context(), bedtime("p1"), now)
	if err != nil {
		t.Fatal(err)
	}
	caller := bedtime()
	caller.Steps = []routines.Step{{Type: routines.StepRoutine, RoutineID: target.ID}}
	called, err := s.CreateRoutine(t.Context(), caller, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRoutine(t.Context(), target.ID); !errors.Is(err, routines.ErrInUse) {
		t.Fatalf("delete in use: %v", err)
	}
	if err := s.DeleteRoutine(t.Context(), called.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRoutine(t.Context(), target.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRoutine(t.Context(), target.ID); !errors.Is(err, routines.ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	all, err := s.Routines(t.Context())
	if err != nil || len(all) != 0 {
		t.Fatalf("left: %+v %v", all, err)
	}
}

func scheduledRun(player, slot string, now time.Time) routines.Run {
	return routines.NewRun(routines.Start{RoutineID: 1, Name: "Bedtime", PlayerID: player, Slot: slot, Scheduled: true,
		Steps: []routines.Step{{Type: routines.StepStop}}}, now)
}

func TestRoutineRunsClaimSlotsOncePerPlayer(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	now := time.UnixMilli(1800000000000)
	first := scheduledRun("p1", "2026-10-30 19:30", now)
	id, err := s.StartRoutineRun(t.Context(), nil, first, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartRoutineRun(t.Context(), nil, scheduledRun("p1", "2026-10-30 19:45", now), now); !errors.Is(err, routines.ErrBusy) {
		t.Fatalf("second active run: %v", err)
	}
	// Ending the first in the same transaction lets the newer start through.
	ended := routines.Record{ID: id, Run: routines.Supersede(first, now)}
	second, err := s.StartRoutineRun(t.Context(), []routines.Record{ended}, scheduledRun("p1", "2026-10-30 19:45", now), now)
	if err != nil {
		t.Fatal(err)
	}
	// The ended run's start time stays claimed, also for a skip.
	skipped := scheduledRun("p1", "2026-10-30 19:30", now)
	skipped.Status, skipped.EndedAt = routines.StatusSkipped, now
	if _, err := s.StartRoutineRun(t.Context(), nil, skipped, now); !errors.Is(err, routines.ErrClaimed) {
		t.Fatalf("claimed twice: %v", err)
	}
	// Another player, and manual runs without a start time, are separate.
	if _, err := s.StartRoutineRun(t.Context(), nil, scheduledRun("p2", "2026-10-30 19:30", now), now); err != nil {
		t.Fatal(err)
	}
	active, err := s.ActiveRoutineRuns(t.Context())
	if err != nil || len(active) != 2 || active[0].ID != second || active[0].Run.Slot != "2026-10-30 19:45" {
		t.Fatalf("active: %+v %v", active, err)
	}
	old, err := s.RoutineRun(t.Context(), id)
	if err != nil || old.Run.Status != routines.StatusSuperseded || !old.SavedAt.Equal(now) {
		t.Fatalf("superseded: %+v %v", old, err)
	}
}

func TestRoutineRunSaveLogAndPrune(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	start := time.UnixMilli(1800000000000)
	ids := make([]int64, 0, 3)
	for i := range 3 {
		at := start.Add(time.Duration(i) * time.Hour)
		run := routines.NewRun(routines.Start{RoutineID: 1, Name: "Now", PlayerID: "p1", Steps: []routines.Step{{Type: routines.StepStop}}}, at)
		id, err := s.StartRoutineRun(t.Context(), nil, run, at)
		if err != nil {
			t.Fatal(err)
		}
		run.Status, run.EndedAt, run.Detail = routines.StatusDone, at.Add(time.Minute), "finished"
		if err := s.SaveRoutineRun(t.Context(), routines.Record{ID: id, Run: run}, at.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	page, err := s.RoutineRuns(t.Context(), routines.RunQuery{Player: "p1", Limit: 2})
	if err != nil || len(page) != 2 || page[0].ID != ids[2] || page[1].ID != ids[1] || page[0].Run.Detail != "finished" {
		t.Fatalf("first page: %+v %v", page, err)
	}
	rest, err := s.RoutineRuns(t.Context(), routines.RunQuery{Before: page[1].Run.StartedAt, BeforeID: page[1].ID})
	if err != nil || len(rest) != 1 || rest[0].ID != ids[0] {
		t.Fatalf("next page: %+v %v", rest, err)
	}
	if other, err := s.RoutineRuns(t.Context(), routines.RunQuery{Player: "p2"}); err != nil || len(other) != 0 {
		t.Fatalf("other player: %+v %v", other, err)
	}
	assertRoutineRunPrune(t, s, start, ids)
}

func assertRoutineRunPrune(t *testing.T, s *Store, start time.Time, ids []int64) {
	t.Helper()
	if err := s.PruneRoutineRuns(t.Context(), start.Add(90*time.Minute)); err != nil {
		t.Fatal(err)
	}
	left, err := s.RoutineRuns(t.Context(), routines.RunQuery{Since: start})
	if err != nil || len(left) != 1 || left[0].ID != ids[2] {
		t.Fatalf("after prune: %+v %v", left, err)
	}
	if err := s.SaveRoutineRun(t.Context(), routines.Record{ID: ids[0], Run: left[0].Run}, start); !errors.Is(err, routines.ErrNotFound) {
		t.Fatalf("save pruned: %v", err)
	}
	if _, err := s.RoutineRun(t.Context(), ids[0]); !errors.Is(err, routines.ErrNotFound) {
		t.Fatalf("read pruned: %v", err)
	}
}
