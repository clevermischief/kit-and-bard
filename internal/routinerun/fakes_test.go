package routinerun

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/library"
	"kitandbard/internal/routines"
	"kitandbard/internal/yoto"
)

type fakeStore struct {
	mu       sync.Mutex
	routines []routines.Routine
	runs     map[int64]routines.Record
	nextID   int64
	last     map[string]string // player|card -> chapter
	pruned   time.Time
}

func (f *fakeStore) Routines(context.Context) ([]routines.Routine, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]routines.Routine(nil), f.routines...), nil
}

func (f *fakeStore) StartRoutineRun(_ context.Context, ended []routines.Record, run routines.Run, now time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	saved := map[int64]routines.Record{}
	for id, record := range f.runs {
		saved[id] = record
	}
	for _, record := range ended {
		record.SavedAt = now
		saved[record.ID] = record
	}
	for _, record := range saved {
		other := record.Run
		if run.Slot != "" && other.Slot == run.Slot && other.RoutineID == run.RoutineID && other.PlayerID == run.PlayerID {
			return 0, routines.ErrClaimed
		}
		if run.Status.Active() && other.Status.Active() && other.PlayerID == run.PlayerID {
			return 0, routines.ErrBusy
		}
	}
	f.nextID++
	saved[f.nextID] = routines.Record{ID: f.nextID, Run: run, SavedAt: now}
	f.runs = saved
	return f.nextID, nil
}

func (f *fakeStore) SaveRoutineRun(_ context.Context, record routines.Record, now time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	record.SavedAt = now
	f.runs[record.ID] = record
	return nil
}

func (f *fakeStore) ActiveRoutineRuns(context.Context) ([]routines.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []routines.Record
	for id := int64(1); id <= f.nextID; id++ {
		if record, ok := f.runs[id]; ok && record.Run.Status.Active() {
			out = append(out, record)
		}
	}
	return out, nil
}

func (f *fakeStore) PruneRoutineRuns(_ context.Context, cutoff time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruned = cutoff
	return nil
}

func (f *fakeStore) LastRoutineChapter(_ context.Context, player, card string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last[player+"|"+card], nil
}

func (f *fakeStore) run(id int64) routines.Run {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs[id].Run
}

type fakeLibrary map[string]yoto.CardDetail

func (f fakeLibrary) Detail(_ context.Context, id string) (yoto.CardDetail, error) {
	detail, ok := f[id]
	if !ok {
		return yoto.CardDetail{}, library.ErrCardMissing
	}
	return detail, nil
}

// harness drives the loop's steps by hand with a fake clock; sent commands are answered
// with reply.
type harness struct {
	t     *testing.T
	r     *Runner
	store *fakeStore
	now   time.Time
	sent  chan actor.ControlRequest
	reply error
}

func newHarness(t *testing.T, rts ...routines.Routine) *harness {
	t.Helper()
	h := &harness{t: t, store: &fakeStore{routines: rts, runs: map[int64]routines.Record{}, last: map[string]string{}},
		now: time.Date(2026, 10, 30, 19, 30, 0, 0, time.UTC), sent: make(chan actor.ControlRequest, 8)}
	details := fakeLibrary{"c1": {Revision: "rev1", Chapters: []yoto.CardChapter{
		{Key: "01", Tracks: []yoto.CardTrack{{Key: "01"}}}, {Key: "02", Tracks: []yoto.CardTrack{{Key: "01"}}}}}}
	r, err := New(Options{Store: h.store, Library: details, Now: func() time.Time { return h.now }, Location: func() *time.Location { return time.UTC },
		Logger: slog.New(slog.DiscardHandler),
		Commands: func(_ context.Context, _ string, request actor.ControlRequest) error {
			h.sent <- request
			return h.reply
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.r = r
	return h
}

func (h *harness) player(id string, edit func(*actor.Snapshot)) {
	s := actor.Snapshot{Player: actor.Identity{ID: id, Model: "v3"}, Connection: "online", Playback: "stopped", CardPresence: "none",
		ControlRevision: "revision-" + id, VolumeStep: new(int64(8))}
	if edit != nil {
		edit(&s)
	}
	h.r.Observe([]actor.Snapshot{s})
	<-h.r.poke
}

// command waits for the next sent command and feeds its result to the loop.
func (h *harness) command() actor.ControlRequest {
	h.t.Helper()
	select {
	case request := <-h.sent:
		h.r.result(h.t.Context(), <-h.r.results)
		return request
	case <-time.After(5 * time.Second):
		h.t.Fatal("no command sent")
		return actor.ControlRequest{}
	}
}

func (h *harness) quiet() {
	h.t.Helper()
	select {
	case request := <-h.sent:
		h.t.Fatalf("unexpected command %+v", request)
	case <-time.After(50 * time.Millisecond):
	}
}

func routine(id int64, steps ...routines.Step) routines.Routine {
	return routines.Routine{ID: id, Revision: 1, Definition: routines.Definition{Name: "R", Enabled: true, Days: "1111111",
		Times: []string{"19:30"}, Players: []string{"p1"}, Steps: steps}}
}
