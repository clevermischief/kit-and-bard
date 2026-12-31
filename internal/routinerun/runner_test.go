package routinerun

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/library"
	"kitandbard/internal/routines"
	"kitandbard/internal/yoto"
)

func TestScheduledStartSendsStepsInOrder(t *testing.T) {
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepVolume, Level: 5}, routines.Step{Type: routines.StepLight, Colour: "#ff8000"}))
	h.player("p1", nil)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	volume := h.command()
	if volume.Action != actor.ActionVolumeSet || *volume.Level != 5 || volume.Revision != "revision-p1" {
		t.Fatalf("volume %+v", volume)
	}
	light := h.command()
	if light.Action != "night_light" || *light.Color != (actor.LightColor{Red: 255, Green: 128}) {
		t.Fatalf("light %+v", light)
	}
	if run := h.store.run(1); run.Status != routines.StatusDone || run.Slot != "2026-10-30 19:30" {
		t.Fatalf("run %+v", run)
	}
	// The same start time is not started twice, also after a reload.
	h.r.Changed()
	if err := h.r.reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	h.r.schedule(t.Context())
	h.r.handled = map[string]time.Time{}
	h.r.schedule(t.Context())
	h.quiet()
	if len(h.store.runs) != 1 {
		t.Fatalf("runs %d", len(h.store.runs))
	}
}

func TestSameMinuteLowestRoutineWins(t *testing.T) {
	h := newHarness(t, routine(2, routines.Step{Type: routines.StepStop}), routine(1, routines.Step{Type: routines.StepWait, Seconds: 600}))
	h.player("p1", nil)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	statuses := map[int64]routines.Status{}
	for _, record := range h.store.runs {
		statuses[record.Run.RoutineID] = record.Run.Status
	}
	if statuses[1] != routines.StatusRunning || statuses[2] != routines.StatusSuperseded {
		t.Fatalf("statuses %v", statuses)
	}
}

func TestRunNowReplacesAndBlocksScheduledStarts(t *testing.T) {
	wait := routines.Step{Type: routines.StepWait, Seconds: 600}
	later := routine(2, wait)
	later.Times = []string{"19:40"}
	h := newHarness(t, routine(1, wait), later)
	h.player("p1", nil)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	manual, err := h.r.runNow(t.Context(), 2, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if h.store.run(1).Status != routines.StatusSuperseded || h.store.run(manual).Status != routines.StatusRunning {
		t.Fatalf("run now did not replace the scheduled run: %+v", h.store.runs)
	}
	h.now = h.now.Add(10 * time.Minute)
	h.r.tick(t.Context())
	for _, record := range h.store.runs {
		if record.Run.Slot == "2026-10-30 19:40" && (record.Run.Status != routines.StatusSkipped || record.Run.Detail != "already_running") {
			t.Fatalf("19:40 start %+v", record.Run)
		}
	}
	if _, err := h.r.runNow(t.Context(), 2, "p9"); !errors.Is(err, ErrNotAssigned) {
		t.Fatalf("unassigned player: %v", err)
	}
	if _, err := h.r.runNow(t.Context(), 9, "p1"); !errors.Is(err, routines.ErrNotFound) {
		t.Fatalf("missing routine: %v", err)
	}
}

func TestNextChapterFollowsLastPlayedAndFinishes(t *testing.T) {
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepNext, CardID: "c1"}))
	h.store.last["p1|c1"] = "01"
	h.player("p1", nil)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	start := h.command()
	if start.Action != "card_start" || start.Start.ChapterKey != "02" || start.Start.TrackKey != "01" || start.Start.Revision != "rev1" {
		t.Fatalf("start %+v", start.Start)
	}
	// After the last chapter nothing is sent and the run notes the card is finished.
	h.store.last["p1|c1"] = "02"
	id, err := h.r.runNow(t.Context(), 1, "p1")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-h.r.results:
		h.r.result(t.Context(), res)
	case <-time.After(5 * time.Second):
		t.Fatal("no result")
	}
	h.quiet()
	run := h.store.run(id)
	if run.Status != routines.StatusDone || len(run.Notes) != 1 || run.Notes[0].Code != "card_finished" {
		t.Fatalf("finished card %+v", run)
	}
}

func TestParentStopCancelsAndOtherCommandsDoNot(t *testing.T) {
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepWait, Seconds: 600}))
	h.player("p1", nil)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	h.r.handle(t.Context(), request{kind: "parent", player: "p1", action: "volume_up"})
	if h.store.run(1).Status != routines.StatusRunning {
		t.Fatal("a parent's volume change ended the run")
	}
	h.r.handle(t.Context(), request{kind: "parent", player: "p1", action: "stop"})
	if run := h.store.run(1); run.Status != routines.StatusCancelled || run.Detail != "parent_stopped" {
		t.Fatalf("run %+v", run)
	}
	if rep := h.r.handle(t.Context(), request{kind: "cancel", runID: 1}); !errors.Is(rep.err, routines.ErrNotFound) {
		t.Fatalf("cancel ended run: %v", rep.err)
	}
}

func TestRestartResumesRecentRunsOnly(t *testing.T) {
	h := newHarness(t)
	wait := []routines.Step{{Type: routines.StepWait, Seconds: 3600}}
	for _, at := range []time.Duration{5 * time.Minute, 40 * time.Minute} {
		run := routines.NewRun(routines.Start{RoutineID: 1, Name: "R", Steps: wait, PlayerID: "p" + at.String()}, h.now.Add(-at))
		run, _ = routines.Advance(run, routines.Input{Kind: routines.InputTick, Player: routines.Player{Online: true}}, h.now.Add(-at))
		if _, err := h.store.StartRoutineRun(t.Context(), nil, run, h.now.Add(-at)); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if h.store.run(1).Status != routines.StatusRunning || len(h.r.runs) != 1 {
		t.Fatalf("recent run not resumed: %+v", h.store.run(1))
	}
	if run := h.store.run(2); run.Status != routines.StatusInterrupted || run.Detail != "restarted" {
		t.Fatalf("old run %+v", run)
	}
	if !h.store.pruned.Equal(h.now.Add(-retention)) {
		t.Fatal("run log not pruned")
	}
}

func TestOutcomesAndColours(t *testing.T) {
	for err, want := range map[error]routines.Outcome{nil: routines.ResultSent, actor.ErrControlUncertain: routines.ResultUncertain,
		actor.ErrControlInvalid: routines.ResultFailed, library.ErrCardMissing: routines.ResultFailed,
		actor.ErrControlBusy: routines.ResultRetry, context.DeadlineExceeded: routines.ResultRetry} {
		if got := outcome(err); got != want {
			t.Fatalf("%v: %s, want %s", err, got, want)
		}
	}
	for _, bad := range []string{"", "ff8000", "#ff80zz", "#ff800"} {
		if _, ok := lightColor(bad); ok {
			t.Fatalf("accepted colour %q", bad)
		}
	}
	detail := yoto.CardDetail{Chapters: []yoto.CardChapter{{Key: "", Tracks: []yoto.CardTrack{{Key: "x"}}}, {Key: "a", Tracks: []yoto.CardTrack{{Key: "1"}}}}}
	if chapter, _, ok := nextChapter(detail, "unknown"); !ok || chapter != "a" {
		t.Fatalf("unknown last chapter starts at %q", chapter)
	}
}

// The runner gives the core what it is told about a stream, and looks again when poked.
func TestAStreamsChapterEndsAPause(t *testing.T) {
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepPauses, Pauses: 1, Seconds: 600}))
	part := routines.StreamPart{Number: 3, Position: 480, Length: 600, Rate: 1, At: h.now}
	h.r.opts.Stream = func(player, card, chapter, track string) (bool, routines.StreamPart) {
		return player == "p1" && card == "c1" && chapter == "01" && track == "01", part
	}
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	h.player("p1", func(s *actor.Snapshot) {
		s.CardID, s.ChapterKey, s.TrackKey, s.CardPresence, s.Playback = "c1", "01", "01", "physical", "playing"
	})
	h.r.observe(t.Context())
	h.quiet()
	h.now = h.now.Add(2 * time.Minute) // well before ten minutes, which would pause anyway
	part = routines.StreamPart{Number: 4, Length: 600, Rate: 1, At: h.now}
	h.r.Poke()
	<-h.r.poke
	h.r.observe(t.Context())
	if c := h.command(); c.Action != "pause" {
		t.Fatalf("sent %+v", c)
	}
}
