package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/routinerun"
	"kitandbard/internal/routines"
)

type fakeRoutines struct {
	err     error
	saved   routines.Routine
	query   routines.RunQuery
	skipped string
	records []routines.Record
}

func (f *fakeRoutines) Routines(context.Context) ([]routines.Routine, error) {
	return []routines.Routine{f.saved}, f.err
}

func (f *fakeRoutines) Create(_ context.Context, def routines.Definition) (routines.Routine, error) {
	f.saved = routines.Routine{ID: 7, Revision: 1, UpdatedAt: time.UnixMilli(1800000000000), Definition: def}
	return f.saved, f.err
}

func (f *fakeRoutines) Update(_ context.Context, r routines.Routine) (routines.Routine, error) {
	r.Revision++
	f.saved = r
	return r, f.err
}

func (f *fakeRoutines) Delete(context.Context, int64) error { return f.err }

func (f *fakeRoutines) RunNow(context.Context, int64, string) (int64, error) { return 42, f.err }

func (f *fakeRoutines) Cancel(context.Context, int64) error { return f.err }

func (f *fakeRoutines) Skip(context.Context, int64) error { return f.err }

func (f *fakeRoutines) SkipSlot(_ context.Context, _ int64, player, slot string) error {
	f.skipped = player + "@" + slot
	return f.err
}

func (f *fakeRoutines) Runs(_ context.Context, query routines.RunQuery) ([]routines.Record, error) {
	f.query = query
	return f.records, f.err
}

func (f *fakeRoutines) Today(context.Context, string) ([]routines.Planned, error) {
	start := time.UnixMilli(1800000000000)
	return []routines.Planned{{RoutineID: 7, Name: "Bed", Slot: routines.Slot{Key: "2027-01-15 08:00", Start: start}, Status: routines.PlanUpcoming}}, f.err
}

func routineFixture(t *testing.T, source RoutineSource) *accountFixture {
	t.Helper()
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) {
			if source != nil {
				o.Routines = source
			}
		})
	return f
}

const routineBody = `{"name":"Bed","enabled":true,"days":"1111111","times":["19:30"],"players":["p1"],"steps":[{"type":"ramp","from":4,"level":2,"seconds":600}]}`

func TestRoutineRoutesSaveAndValidate(t *testing.T) {
	source := &fakeRoutines{}
	f := routineFixture(t, source)
	w := f.request(t, "POST", "/api/v1/routines", routineBody)
	var view RoutineView
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.ID != 7 || *view.Steps[0].From != 4 || view.UpdatedAt != 1800000000000 {
		t.Fatalf("create %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/routines/7", routineBody); w.Code != 400 {
		t.Fatalf("update without revision %d", w.Code)
	}
	revised := strings.Replace(routineBody, `{"name"`, `{"revision":1,"name"`, 1)
	if w := f.request(t, "PUT", "/api/v1/routines/7", revised); w.Code != 200 || source.saved.Revision != 2 {
		t.Fatalf("update %d", w.Code)
	}
	source.err = &routines.ValidationError{Step: 1, Field: "seconds"}
	w = f.request(t, "POST", "/api/v1/routines", routineBody)
	if w.Code != 400 || !strings.Contains(w.Body.String(), `"field":"seconds","step":1`) {
		t.Fatalf("invalid %d %s", w.Code, w.Body)
	}
	assertRoutineErrors(t, f, source)
}

func assertRoutineErrors(t *testing.T, f *accountFixture, source *fakeRoutines) {
	t.Helper()
	for err, code := range map[error]int{routines.ErrConflict: 409, routines.ErrInUse: 409, routines.ErrNotFound: 404, routinerun.ErrTooMany: 409,
		routinerun.ErrNotRunning: 503} {
		source.err = err
		if w := f.request(t, "DELETE", "/api/v1/routines/7", ""); w.Code != code {
			t.Fatalf("%v: %d, want %d", err, w.Code, code)
		}
	}
	if w := f.request(t, "POST", "/api/v1/routines", `{"name":"x","unknown":1}`); w.Code != 400 {
		t.Fatalf("unknown field %d", w.Code)
	}
	if w := f.request(t, "DELETE", "/api/v1/routines/abc", ""); w.Code != 404 {
		t.Fatalf("bad id %d", w.Code)
	}
	if w := routineFixture(t, nil).request(t, "GET", "/api/v1/routines", ""); w.Code != 503 {
		t.Fatalf("no service %d", w.Code)
	}
}

func TestRoutineRunRoutes(t *testing.T) {
	source := &fakeRoutines{records: []routines.Record{{ID: 3, Run: routines.Run{RoutineID: 7, Name: "Bed", PlayerID: "p1", Status: routines.StatusRunning,
		Step: 1, Steps: []routines.Step{{Type: routines.StepVolume}, {Type: routines.StepWait}}, StartedAt: time.UnixMilli(1800000000000)}}}}
	f := routineFixture(t, source)
	if w := f.request(t, "POST", "/api/v1/routines/7/run", `{"player_id":"p1"}`); w.Code != 202 || !strings.Contains(w.Body.String(), `"run_id":42`) {
		t.Fatalf("run now %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/routines/7/run", `{"player_id":""}`); w.Code != 400 {
		t.Fatalf("empty player %d", w.Code)
	}
	if w := f.request(t, "POST", "/api/v1/routines/7/skip", `{"player_id":"p1","slot":"2027-01-15 08:00"}`); w.Code != 204 || source.skipped != "p1@2027-01-15 08:00" {
		t.Fatalf("skip slot %d %s", w.Code, source.skipped)
	}
	w := f.request(t, "GET", "/api/v1/routines/runs?player=p1&before=1800000000000&before_id=9&limit=500", "")
	if w.Code != 200 || source.query.Limit != 200 || source.query.BeforeID != 9 || source.query.Player != "p1" || !strings.Contains(w.Body.String(), `"step_type":"wait"`) {
		t.Fatalf("runs %d %+v %s", w.Code, source.query, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/routines/runs?limit=-1", ""); w.Code != 400 {
		t.Fatalf("bad limit %d", w.Code)
	}
	if w := f.request(t, "GET", "/api/v1/routines/today?player=p1", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"upcoming"`) {
		t.Fatalf("today %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/routines/today", ""); w.Code != 400 {
		t.Fatalf("today without player %d", w.Code)
	}
	assertRunSteering(t, f, source)
}

func assertRunSteering(t *testing.T, f *accountFixture, source *fakeRoutines) {
	t.Helper()
	for _, path := range []string{"/api/v1/routines/runs/3/cancel", "/api/v1/routines/runs/3/skip"} {
		if w := f.request(t, "POST", path, ""); w.Code != 204 {
			t.Fatalf("%s %d", path, w.Code)
		}
	}
	source.err = routines.ErrClaimed
	if w := f.request(t, "POST", "/api/v1/routines/7/skip", `{"player_id":"p1","slot":"2027-01-15 08:00"}`); w.Code != 409 {
		t.Fatalf("taken slot %d", w.Code)
	}
}

func TestRoutineEventsJoinTheStreamWithoutReplacingSnapshots(t *testing.T) {
	events := testEvents(t)
	events.Publish(PlayerList{Status: "ready", Players: []PlayerView{}})
	client, err := events.subscribe("")
	if err != nil {
		t.Fatal(err)
	}
	defer events.unsubscribe(client)
	<-client.queue // the current snapshot
	events.PublishRoutine(routinerun.RoutineEvent{RunID: 3, Status: routines.StatusDone})
	frame := <-client.queue
	if frame.kind != "routine" || !strings.Contains(frame.data, `"run_id":3`) || events.Current().Status != "ready" {
		t.Fatalf("frame %+v", frame)
	}
	for range 40 { // a full queue skips routine events
		events.PublishRoutine(routinerun.RoutineEvent{RunID: 4})
	}
	if len(client.queue) != cap(client.queue) {
		t.Fatal("queue not bounded")
	}
}
