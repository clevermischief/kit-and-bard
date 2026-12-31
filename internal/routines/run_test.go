package routines

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// driver feeds a run with a fake clock and a player the test changes.
type driver struct {
	t      *testing.T
	run    Run
	now    time.Time
	player Player
	sent   []Command
	chain  int64
}

func ptr[T any](v T) *T { return &v }

func newDriver(t *testing.T, steps []Step, scheduled bool) *driver {
	t.Helper()
	now := time.Unix(1800000000, 0)
	d := &driver{t: t, now: now, player: Player{Online: true, Model: "v3", Playback: "stopped", VolumeStep: ptr(8)}}
	d.run = NewRun(Start{RoutineID: 1, Name: "Bedtime", Steps: steps, PlayerID: "p1", Scheduled: scheduled}, now)
	return d
}

func (d *driver) apply(in Input) *Command {
	d.t.Helper()
	in.Player = d.player
	var out Output
	d.run, out = Advance(d.run, in, d.now)
	// Every state must survive being saved and loaded.
	body, err := json.Marshal(d.run)
	if err != nil {
		d.t.Fatal(err)
	}
	var loaded Run
	if err := json.Unmarshal(body, &loaded); err != nil {
		d.t.Fatal(err)
	}
	if !reflect.DeepEqual(normalise(loaded), normalise(d.run)) {
		d.t.Fatalf("run did not round-trip:\n%+v\n%+v", loaded, d.run)
	}
	if out.Chain != 0 {
		d.chain = out.Chain
	}
	if out.Command != nil {
		d.sent = append(d.sent, *out.Command)
	}
	return out.Command
}

// normalise drops monotonic clock readings so reflect.DeepEqual compares instants.
func normalise(r Run) Run {
	body, _ := json.Marshal(r)
	var out Run
	_ = json.Unmarshal(body, &out)
	return out
}

func (d *driver) observe() *Command { return d.apply(Input{Kind: InputObserve}) }
func (d *driver) tick() *Command    { return d.apply(Input{Kind: InputTick}) }
func (d *driver) ok() *Command {
	return d.apply(Input{Kind: InputResult, Result: Result{Outcome: ResultSent}})
}
func (d *driver) advance(by time.Duration) { d.now = d.now.Add(by) }

func (d *driver) expect(c *Command, action string) {
	d.t.Helper()
	if c == nil || c.Action != action {
		d.t.Fatalf("want %s, got %+v (run %+v)", action, c, d.run)
	}
}

func (d *driver) status(want Status, detail string) {
	d.t.Helper()
	if d.run.Status != want || d.run.Detail != detail {
		d.t.Fatalf("status %s/%s, want %s/%s", d.run.Status, d.run.Detail, want, detail)
	}
}

func (d *driver) playing(card, chapter, track string, position, length int64) {
	d.player.CardID, d.player.ChapterKey, d.player.TrackKey = card, chapter, track
	d.player.Presence, d.player.Playback = "remote", "playing"
	d.player.Position, d.player.Duration, d.player.PositionAt = ptr(position), ptr(length), d.now
}

func TestBedtimeRunsInOrder(t *testing.T) {
	d := newDriver(t, []Step{
		{Type: StepVolume, Level: 6},
		{Type: StepLight, Colour: "#ff8c00"},
		{Type: StepPlay, CardID: "c1", ChapterKey: "01", TrackKey: "01", Scope: ScopeChapter, Wait: true},
		{Type: StepSleep, Seconds: 1800},
	}, false)
	c := d.observe()
	d.expect(c, "volume_set")
	if c.Level != 6 || d.observe() != nil {
		t.Fatal("volume level wrong or command sent twice while pending")
	}
	d.expect(d.ok(), "night_light")
	d.expect(d.ok(), "card_start")
	if d.sent[2].ChapterKey != "01" || d.sent[2].TrackKey != "01" {
		t.Fatalf("start %+v", d.sent[2])
	}
	if d.ok() != nil || d.run.S.Phase != "starting" {
		t.Fatalf("phase %s", d.run.S.Phase)
	}
	d.advance(2 * time.Second)
	d.playing("c1", "01", "01", 0, 300)
	d.observe()
	// The track ends and the next track of the same chapter starts: keep listening.
	d.advance(300 * time.Second)
	d.playing("c1", "01", "02", 0, 200)
	if d.observe() != nil || d.run.Status != StatusRunning {
		t.Fatalf("ended early: %+v", d.run)
	}
	// The chapter ends and the card goes on to the next one: stop it, then the sleep step.
	d.advance(200 * time.Second)
	d.playing("c1", "02", "01", 0, 100)
	d.expect(d.observe(), "stop")
	d.expect(d.ok(), "sleep_timer")
	d.ok()
	d.status(StatusDone, "")
}

func TestScheduledRunWaitsForPlayer(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepStop}}, true)
	d.player.Online = false
	d.observe()
	d.advance(10 * time.Minute)
	d.tick()
	if d.run.Status != StatusWaiting || !NextWake(d.run).Equal(d.run.StartedAt.Add(StartWindow)) {
		t.Fatalf("not waiting: %+v", d.run)
	}
	d.player.Online, d.player.Playback = true, "playing"
	d.expect(d.observe(), "stop")

	late := newDriver(t, []Step{{Type: StepStop}}, true)
	late.player.Online = false
	late.advance(StartWindow)
	late.tick()
	late.status(StatusSkipped, "player_off")

	now := newDriver(t, []Step{{Type: StepStop}}, false)
	now.player.Online = false
	now.observe()
	now.status(StatusSkipped, "player_off")
}

func TestChildChoiceEndsRun(t *testing.T) {
	steps := []Step{{Type: StepWait, Seconds: 600}, {Type: StepStop}}
	d := newDriver(t, steps, false)
	d.playing("c1", "01", "01", 0, 300)
	d.observe()
	d.player.Presence, d.player.CardID = "physical", "c9"
	d.advance(time.Minute)
	d.observe()
	d.status(StatusYielded, "card_inserted")

	d = newDriver(t, steps, false)
	d.playing("c1", "01", "01", 0, 300)
	d.observe()
	d.advance(time.Minute)
	d.player.Playback = "paused"
	d.observe()
	d.status(StatusYielded, "paused_on_player")

	d = newDriver(t, steps, false)
	d.observe()
	d.player.Presence, d.player.CardID = "alarm", "alarm-1"
	d.observe()
	d.status(StatusYielded, "alarm")

	d = newDriver(t, steps, false)
	d.observe()
	d.player.Online = false
	d.observe()
	d.advance(offlineLimit)
	d.tick()
	d.status(StatusYielded, "player_off")
}

func TestParentCommands(t *testing.T) {
	steps := []Step{{Type: StepWait, Seconds: 600}}
	d := newDriver(t, steps, false)
	d.playing("c1", "01", "01", 0, 300)
	d.observe()
	d.advance(time.Minute)
	d.apply(Input{Kind: InputParent, Action: "pause"})
	d.player.Playback = "paused"
	d.observe()
	if d.run.Status != StatusRunning {
		t.Fatal("a parent's pause ended the run")
	}
	d.apply(Input{Kind: InputParent, Action: "pause_all"})
	d.status(StatusCancelled, "parent_stopped")

	d = newDriver(t, steps, false)
	d.observe()
	d.apply(Input{Kind: InputCancel})
	d.status(StatusCancelled, "cancelled")
	if c := d.observe(); c != nil {
		t.Fatal("ended run sent a command")
	}
}

func TestChildVolumeIsKept(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepWait, Seconds: 60}, {Type: StepVolume, Level: 3}, {Type: StepRamp, Level: 1, Seconds: 120}, {Type: StepStop}}, false)
	d.observe()
	d.advance(20 * time.Second)
	d.player.VolumeStep = ptr(10)
	d.observe()
	d.advance(time.Minute)
	d.player.Playback = "playing"
	d.expect(d.tick(), "stop") // both volume steps passed over
	if len(d.run.Notes) != 3 || d.run.Notes[0].Code != "volume_kept" {
		t.Fatalf("notes %+v", d.run.Notes)
	}
}

func TestOurOwnVolumeIsNotTheChilds(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepVolume, Level: 4}, {Type: StepWait, Seconds: 60}, {Type: StepVolume, Level: 2}}, false)
	d.expect(d.observe(), "volume_set")
	d.ok()
	d.player.VolumeStep = ptr(4)
	d.advance(2 * time.Second)
	d.observe()
	d.advance(time.Minute)
	d.expect(d.tick(), "volume_set")
	if d.run.ChildVolume {
		t.Fatal("own volume taken as the child's")
	}
}

func TestRampStepsOverTime(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepRamp, Level: 5, Seconds: 300}}, false)
	if d.observe() != nil || !NextWake(d.run).Equal(d.now.Add(100*time.Second)) {
		t.Fatalf("ramp should wait 100 s per step: %+v", d.run.S)
	}
	for _, level := range []int{7, 6, 5} {
		d.advance(100 * time.Second)
		c := d.tick()
		d.expect(c, "volume_set")
		if c.Level != level {
			t.Fatalf("level %d, want %d", c.Level, level)
		}
		d.ok()
		d.player.VolumeStep = ptr(level)
		d.advance(time.Second)
		d.observe()
		d.advance(-time.Second)
	}
	d.advance(100 * time.Second)
	d.tick()
	d.status(StatusDone, "")
}

func TestModelAndTimerChecks(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepLight, Colour: "#ffffff"}, {Type: StepSleep, Seconds: 1800}, {Type: StepStop}}, false)
	d.player.Model = "mini"
	d.player.SleepActive, d.player.SleepSeconds = true, 900
	d.player.Playback = "playing"
	d.expect(d.observe(), "stop")
	if len(d.run.Notes) != 2 || d.run.Notes[0].Code != "light_skipped" || d.run.Notes[1].Code != "sleep_kept" {
		t.Fatalf("notes %+v", d.run.Notes)
	}
}

func TestSkipOnPlayerYields(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepPlay, CardID: "c1", Wait: true}}, false)
	d.expect(d.observe(), "card_start")
	d.ok()
	d.playing("c1", "01", "01", 0, 300)
	d.advance(15 * time.Second)
	d.playing("c1", "01", "01", 10, 300)
	d.observe()
	d.advance(30 * time.Second)
	d.playing("c1", "02", "01", 0, 300)
	d.observe()
	d.status(StatusYielded, "skipped_on_player")
}

func TestPlayEndsWithCard(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepPlay, CardID: "c1", Wait: true}}, false)
	d.observe()
	d.ok()
	d.playing("c1", "01", "01", 0, 30)
	d.observe()
	d.advance(31 * time.Second)
	d.playing("c1", "02", "01", 0, 30) // natural chapter change: whole card keeps going
	d.observe()
	d.player.Playback, d.player.CardID = "stopped", ""
	d.observe()
	d.status(StatusDone, "")
	if len(d.sent) != 1 {
		t.Fatalf("card scope must not stop the card: %+v", d.sent)
	}
}

func TestCardDidNotStart(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepPlay, CardID: "c1", Wait: true}}, false)
	d.observe()
	d.ok()
	d.advance(startTimeout)
	d.tick()
	d.status(StatusFailed, "card_did_not_start")
}

func TestNextChapterResolvedAndFinished(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepNext, CardID: "c1", Wait: true}, {Type: StepStop}}, false)
	c := d.observe()
	if c == nil || !c.NextChapter {
		t.Fatalf("next chapter not asked: %+v", c)
	}
	d.apply(Input{Kind: InputResult, Result: Result{Outcome: ResultSent, ChapterKey: "05", TrackKey: "01"}})
	d.playing("c1", "05", "01", 0, 600)
	d.observe()
	d.advance(600 * time.Second)
	d.playing("c1", "06", "01", 0, 600)
	d.expect(d.observe(), "stop")

	d = newDriver(t, []Step{{Type: StepNext, CardID: "c1", Wait: true}, {Type: StepStop}}, false)
	d.player.Playback = "playing"
	d.observe()
	d.expect(d.apply(Input{Kind: InputResult, Result: Result{Outcome: ResultFinished}}), "stop")
	if d.run.Notes[0].Code != "card_finished" {
		t.Fatalf("notes %+v", d.run.Notes)
	}
}

func TestRetriesAndFailures(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepVolume, Level: 3}}, false)
	d.observe()
	for range maxRetries {
		d.apply(Input{Kind: InputResult, Result: Result{Outcome: ResultRetry}})
		d.expect(d.observe(), "volume_set")
	}
	d.apply(Input{Kind: InputResult, Result: Result{Outcome: ResultRetry}})
	d.status(StatusFailed, "command_rejected")

	d = newDriver(t, []Step{{Type: StepVolume, Level: 3}}, false)
	d.observe()
	d.apply(Input{Kind: InputResult, Result: Result{Outcome: ResultFailed}})
	d.status(StatusFailed, "command_failed")
}

func TestChainAndLimit(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepRoutine, RoutineID: 4}}, false)
	d.observe()
	d.status(StatusDone, "chained")
	if d.chain != 4 {
		t.Fatalf("chain %d", d.chain)
	}
	d = newDriver(t, []Step{{Type: StepRoutine, RoutineID: 4}}, false)
	d.run.Depth = MaxChain
	d.observe()
	d.status(StatusFailed, "chain_limit")
}

func TestSkipStep(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepWait, Seconds: 600}, {Type: StepStop}}, false)
	d.player.Playback = "playing"
	d.observe()
	d.expect(d.apply(Input{Kind: InputSkip}), "stop")
}

func TestSupersede(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepWait, Seconds: 600}}, false)
	d.observe()
	d.run = Supersede(d.run, d.now)
	d.status(StatusSuperseded, "replaced")
}

func TestResume(t *testing.T) {
	d := newDriver(t, []Step{{Type: StepWait, Seconds: 600}}, false)
	d.observe()
	run, _ := Resume(d.run, d.now, d.now.Add(StartWindow))
	if run.Status != StatusInterrupted {
		t.Fatalf("status %s", run.Status)
	}

	// An idempotent command in flight is sent again.
	d = newDriver(t, []Step{{Type: StepVolume, Level: 3}}, false)
	d.observe()
	d.run, _ = Resume(d.run, d.now, d.now.Add(time.Minute))
	d.advance(time.Minute)
	d.expect(d.observe(), "volume_set")

	// A card start in flight is never sent again: wait for it to show instead.
	d = newDriver(t, []Step{{Type: StepPlay, CardID: "c1", Wait: true}}, false)
	d.observe()
	var out Output
	d.run, out = Resume(d.run, d.now, d.now.Add(time.Minute))
	d.advance(time.Minute)
	if out.Command != nil || d.observe() != nil || d.run.S.Phase != "starting" {
		t.Fatalf("card start resent: %+v", d.run.S)
	}

	// A card put in while the server was down still ends the run.
	d = newDriver(t, []Step{{Type: StepWait, Seconds: 600}}, false)
	d.observe()
	d.run, _ = Resume(d.run, d.now, d.now.Add(time.Minute))
	d.player.Presence, d.player.CardID = "physical", "c9"
	d.observe()
	d.status(StatusYielded, "card_inserted")
}
