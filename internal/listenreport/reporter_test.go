package listenreport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/builder"
	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/services"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

// Yoto encodes media references with base64url.
const (
	sha1 = "TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY"
	sha2 = "4FnaOzqxAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

type fakes struct {
	mu         sync.Mutex
	settings   []Settings
	queue      map[string]Queued
	sent       []services.ListeningReport
	sendErr    error
	entries    []history.Entry
	heard      []listeners.Heard
	profiles   []listeners.Listener
	unreadable int
	// studioTracks are the own cards' tracks Studio knows, by "card/chapter/track".
	studioTracks map[string]string
	logs         []string
}

func (f *fakes) Info(msg string, args ...any) {
	f.logs = append(f.logs, fmt.Sprint(append([]any{msg}, args...)...))
}
func (f *fakes) Warn(msg string, args ...any) {
	f.logs = append(f.logs, fmt.Sprint(append([]any{msg}, args...)...))
}

func (f *fakes) ReportSettings(context.Context) ([]Settings, error) { return f.settings, nil }
func (f *fakes) SaveReportSettings(_ context.Context, s Settings, _ time.Time) error {
	f.settings = []Settings{s}
	return nil
}
func (f *fakes) QueueReports(_ context.Context, reports []Queued, now time.Time) error {
	for _, q := range reports {
		if _, ok := f.queue[q.Report.ID]; !ok {
			q.Created = now
			f.queue[q.Report.ID] = q
		}
	}
	return nil
}
func (f *fakes) DueReports(context.Context, time.Time, int) ([]Queued, error) {
	var out []Queued
	for _, q := range f.queue {
		out = append(out, q)
	}
	return out, nil
}
func (f *fakes) DelayReport(context.Context, string, time.Time) error { return nil }
func (f *fakes) DeleteReport(_ context.Context, id string) error {
	delete(f.queue, id)
	return nil
}
func (f *fakes) PruneReports(context.Context, time.Time) error { return nil }

// Two pieces of one title: chapter 1 (10 min from 0) and chapter 2 (10 min from 600 s).
func copied(sha string) studio.Copied {
	if sha == sha1 {
		return studio.Copied{Service: 1, Item: "item-17", Piece: "pc-1", Parts: []int{1}, Start: 0, End: 600, Audio: builder.AudioRef{SHA256: sha1}}
	}
	return studio.Copied{Service: 1, Item: "item-17", Piece: "pc-2", Parts: []int{2}, Start: 600, End: 1200, Audio: builder.AudioRef{SHA256: sha2}}
}

func (f *fakes) CopiedByAudio(_ context.Context, sha string) (studio.Copied, bool, error) {
	return copied(sha), sha == sha1 || sha == sha2, nil
}
func (f *fakes) CardTrackAudio(_ context.Context, card, chapter, track string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sha, ok := f.studioTracks[card+"/"+chapter+"/"+track]
	return sha, ok, nil
}

func (f *fakes) CopiedOfTitle(context.Context, int64, string) ([]studio.Copied, error) {
	return []studio.Copied{copied(sha1), copied(sha2)}, nil
}

// Sources reads card1's saved body as the library does; unreadable answers an error that
// many times first, as for a card just made that the library has not read yet.
func (f *fakes) Sources(_ context.Context, card string) (yoto.CardSources, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.unreadable > 0 {
		f.unreadable--
		return nil, errors.New("card not in the library yet")
	}
	if card != "card1" {
		return yoto.CardSources{}, nil
	}
	return yoto.ParseCardSources(json.RawMessage(`{"card":{"content":{"chapters":[{"key":"01","tracks":[{"key":"01","type":"audio","trackUrl":"yoto:#` + sha1 +
		`"}]},{"key":"02","tracks":[{"key":"01","type":"audio","trackUrl":"yoto:#` + sha2 + `"}]}]}}}`))
}
func (f *fakes) HistoryReport(context.Context, history.Filter) ([]history.Entry, error) {
	return f.entries, nil
}
func (f *fakes) HeardBetween(context.Context, time.Time, time.Time) ([]listeners.Heard, error) {
	return f.heard, nil
}
func (f *fakes) Overview(context.Context) (listeners.Overview, error) {
	return listeners.Overview{Listeners: f.profiles}, nil
}
func (f *fakes) ReportListening(_ context.Context, _ int64, _ string, r services.ListeningReport) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, r)
	return nil
}

type fixture struct {
	*Reporter
	f   *fakes
	now time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fakes{queue: map[string]Queued{}, settings: []Settings{{Connection: 1, Enabled: true, Who: map[int64]string{7: "listener-1"}}},
		profiles: []listeners.Listener{{ID: 7, Name: "Sam", Players: []string{"p1"}}}}
	x := &fixture{f: f, now: time.UnixMilli(1800000000000)}
	r, err := New(Options{Store: f, Copies: f, Cards: f, Activity: f, Sender: f, Now: func() time.Time { return x.now }, Logger: f})
	if err != nil {
		t.Fatal(err)
	}
	x.Reporter = r
	return x
}

// play reports a player playing card1 at chapter/track 01 at pos seconds, at ms.
func (x *fixture) play(chapter string, pos int64, at time.Time, connection, playback string) {
	p := pos
	x.Update("ready", []actor.Snapshot{{Player: actor.Identity{ID: "p1"}, Connection: connection, Playback: playback, CardID: "card1",
		ChapterKey: chapter, TrackKey: "01", Position: &p, PositionObservedAt: at.UnixMilli()}})
}

// settleAndSend moves the clock past the settle time and runs a round.
func (x *fixture) settleAndSend(t *testing.T, after time.Time) {
	t.Helper()
	x.now = after.Add(settle + time.Second)
	x.Round(t.Context())
}

func TestAStretchOfACopiedCardIsReportedForTheLinkedChild(t *testing.T) {
	x := newFixture(t)
	start := x.now
	for i := int64(0); i <= 60; i += 10 {
		x.play("01", 100+i, start.Add(time.Duration(i)*time.Second), "online", "playing")
	}
	x.play("01", 160, start.Add(70*time.Second), "online", "paused")
	x.settleAndSend(t, start.Add(70*time.Second))
	if len(x.f.sent) != 1 {
		t.Fatal(x.f.sent)
	}
	r := x.f.sent[0]
	if r.Listener != "listener-1" || r.From != 100 || r.To != 160 || r.Heard != 60 || r.Inferred || r.Finished || len(r.FinishedParts) != 0 || !strings.HasPrefix(r.ID, "kb-") {
		t.Fatalf("%+v", r)
	}
	// The same stretch is never sent twice, and a sent report leaves the queue.
	x.Round(t.Context())
	if len(x.f.sent) != 1 || len(x.f.queue) != 0 {
		t.Fatal(x.f.sent, x.f.queue)
	}
}

func TestNobodyWeKnowAndNoMatchAreNotReported(t *testing.T) {
	for name, change := range map[string]func(*fakes){
		"nobody we know": func(f *fakes) {
			f.entries = []history.Entry{{ID: "e1", PlayerID: "p1", CardID: "card1"}}
			f.heard = []listeners.Heard{{EntryID: "e1", Listeners: []int64{}}}
		},
		"no match, don't report": func(f *fakes) { f.settings[0].Who = map[int64]string{} },
		"reports off":            func(f *fakes) { f.settings[0].Enabled = false },
	} {
		t.Run(name, func(t *testing.T) {
			x := newFixture(t)
			change(x.f)
			start := x.now
			x.play("01", 0, start, "online", "playing")
			x.play("01", 30, start.Add(30*time.Second), "online", "playing")
			x.play("01", 30, start.Add(31*time.Second), "online", "stopped")
			x.settleAndSend(t, start.Add(31*time.Second))
			if len(x.f.sent) != 0 {
				t.Fatal(x.f.sent)
			}
		})
	}
}

func TestTheParentsAnswerWinsAndTheDefaultFillsIn(t *testing.T) {
	x := newFixture(t)
	x.f.settings[0].Who[9] = "listener-2"
	x.f.entries = []history.Entry{{ID: "e1", PlayerID: "p1", CardID: "card1"}}
	x.f.heard = []listeners.Heard{{EntryID: "e1", Listeners: []int64{9}}}
	start := x.now
	x.play("01", 0, start, "online", "playing")
	x.play("01", 20, start.Add(20*time.Second), "online", "playing")
	x.play("01", 20, start.Add(21*time.Second), "online", "paused")
	x.settleAndSend(t, start.Add(21*time.Second))
	if len(x.f.sent) != 1 || x.f.sent[0].Listener != "listener-2" {
		t.Fatal(x.f.sent)
	}
	y := newFixture(t)
	y.f.settings[0].Who, y.f.settings[0].Default = map[int64]string{}, "listener-3"
	y.play("01", 0, start, "online", "playing")
	y.play("01", 20, start.Add(20*time.Second), "online", "playing")
	y.play("01", 20, start.Add(21*time.Second), "online", "paused")
	y.settleAndSend(t, start.Add(21*time.Second))
	if len(y.f.sent) != 1 || y.f.sent[0].Listener != "listener-3" {
		t.Fatal(y.f.sent)
	}
}

func TestChaptersHeardWhileOfflineAreInferredOnlyWhenTurnedOnAndPossible(t *testing.T) {
	run := func(offline bool, gap time.Duration) []services.ListeningReport {
		x := newFixture(t)
		x.f.settings[0].Offline = offline
		start := x.now
		x.play("01", 500, start, "online", "playing")
		x.play("01", 530, start.Add(30*time.Second), "online", "playing")
		x.play("01", 530, start.Add(31*time.Second), "offline", "unknown")
		back := start.Add(gap)
		x.play("02", 300, back, "online", "playing")
		x.play("02", 330, back.Add(30*time.Second), "online", "playing")
		x.play("02", 330, back.Add(31*time.Second), "online", "paused")
		x.settleAndSend(t, back.Add(31*time.Second))
		return x.f.sent
	}
	if sent := run(false, time.Hour); len(sent) != 2 || sent[0].Inferred || sent[1].Inferred {
		t.Fatal("inferred while the setting is off", sent)
	}
	sent := run(true, time.Hour)
	var inferred *services.ListeningReport
	for i := range sent {
		if sent[i].Inferred {
			inferred = &sent[i]
		}
	}
	// Seen at 530 s on the title, then at 900 s (600 + 300): 370 s heard, chapter 1 finished.
	if len(sent) != 3 || inferred == nil || inferred.From != 530 || inferred.To != 900 || inferred.Heard != 370 || len(inferred.FinishedParts) != 1 || inferred.FinishedParts[0] != 1 {
		t.Fatalf("%+v", sent)
	}
	// Five minutes away is less than the 370 s of audio between: not inferred.
	if sent := run(true, 5*time.Minute); len(sent) != 2 {
		t.Fatal("inferred more than could have played", sent)
	}
}

func TestReportsTheServiceCannotTakeNowWaitAndRefusalsAreDropped(t *testing.T) {
	x := newFixture(t)
	x.f.sendErr = services.Failure{Code: services.FailUnavailable}
	start := x.now
	x.play("01", 0, start, "online", "playing")
	x.play("01", 20, start.Add(20*time.Second), "online", "playing")
	x.play("01", 20, start.Add(21*time.Second), "online", "paused")
	x.settleAndSend(t, start.Add(21*time.Second))
	if len(x.f.queue) != 1 {
		t.Fatal("a report the service could not take was not kept", x.f.queue)
	}
	x.f.sendErr = services.Failure{Code: services.FailListener}
	x.Round(t.Context())
	if len(x.f.queue) != 0 {
		t.Fatal("a refused report was kept")
	}
}

func TestALongStretchIsReportedEveryFiveMinutes(t *testing.T) {
	x := newFixture(t)
	start := x.now
	for i := int64(0); i <= 420; i += 10 {
		x.play("01", i, start.Add(time.Duration(i)*time.Second), "online", "playing")
	}
	x.settleAndSend(t, start.Add(420*time.Second))
	if len(x.f.sent) != 1 || x.f.sent[0].From != 0 || x.f.sent[0].To != 300 {
		t.Fatal(x.f.sent)
	}
}

func TestSettingsAreChecked(t *testing.T) {
	p := Preferences{Store: &fakes{}, Now: time.Now}
	for _, s := range []Settings{{}, {Connection: 1, Default: "a b"}, {Connection: 1, Who: map[int64]string{0: "x"}}, {Connection: 1, Who: map[int64]string{1: ".."}}} {
		if err := p.Save(t.Context(), s); err != ErrInvalid {
			t.Fatal(s, err)
		}
	}
	got, err := p.For(t.Context(), 4)
	if err != nil || got.Enabled || got.Offline || got.Default != "" || got.Connection != 4 {
		t.Fatal("settings are not off until turned on", got, err)
	}
}

// Playback example: a copied card started from the dashboard on a Mini, the
// credits and then chapter 2 heard for about 45 seconds, then paused from the dashboard. Who
// is who is empty and the default listener is set; the card's body was not readable at
// first. Both stretches are reported for the default listener.
func TestTheHouseholdTrialIsReported(t *testing.T) {
	x := newFixture(t)
	x.f.settings = []Settings{{Connection: 1, Enabled: true, Who: map[int64]string{}, Default: "b70ef85db"}}
	x.f.profiles = []listeners.Listener{{ID: 7, Name: "child", Players: []string{"p1"}}}
	x.f.unreadable = 2
	start := x.now
	at := func(s int) time.Time { return start.Add(time.Duration(s) * time.Second) }
	for s := 0; s <= 15; s += 5 {
		x.play("01", int64(s), at(s), "online", "playing")
	}
	for s := 20; s <= 45; s += 5 {
		x.play("02", int64(s-20), at(s), "online", "playing")
	}
	x.play("02", 25, at(46), "online", "paused")
	x.settleAndSend(t, at(46)) // the card is not readable yet: kept for the next round, said once for each
	if len(x.f.sent) != 0 || len(x.f.logs) != 2 || !strings.Contains(x.f.logs[0], "card_unreadable") {
		t.Fatal(x.f.sent, x.f.logs)
	}
	x.now = x.now.Add(round)
	x.Round(t.Context())
	if len(x.f.sent) != 2 || x.f.sent[0].Listener != "b70ef85db" || x.f.sent[1].Listener != "b70ef85db" {
		t.Fatalf("%+v %v", x.f.sent, x.f.logs)
	}
	credits, chapter := x.f.sent[0], x.f.sent[1]
	if credits.From > chapter.From {
		credits, chapter = chapter, credits
	}
	if credits.From != 0 || credits.To != 15 || chapter.From != 600 || chapter.To != 625 || chapter.Heard != 25 {
		t.Fatalf("%+v %+v", credits, chapter)
	}
}

func TestADroppedStretchOfACopiedCardIsLoggedByReasonOnly(t *testing.T) {
	x := newFixture(t)
	x.f.settings[0].Who = map[int64]string{}
	start := x.now
	x.play("01", 0, start, "online", "playing")
	x.play("01", 20, start.Add(20*time.Second), "online", "playing")
	x.play("01", 20, start.Add(21*time.Second), "online", "paused")
	x.settleAndSend(t, start.Add(21*time.Second))
	if len(x.f.sent) != 0 || len(x.f.logs) != 1 || !strings.Contains(x.f.logs[0], "no_listener") || strings.Contains(x.f.logs[0], "card1") {
		t.Fatal(x.f.logs)
	}
}

// A card Studio made is known by the body it pushed, even when the library's saved body has
// playable addresses rather than references.
func TestStudiosOwnRecordOfACardComesFirst(t *testing.T) {
	x := newFixture(t)
	x.f.unreadable = 1000 // the library never answers
	x.f.studioTracks = map[string]string{"card1/01/01": sha1}
	start := x.now
	x.play("01", 0, start, "online", "playing")
	x.play("01", 15, start.Add(15*time.Second), "online", "playing")
	x.play("01", 15, start.Add(16*time.Second), "online", "paused")
	x.settleAndSend(t, start.Add(16*time.Second))
	if len(x.f.sent) != 1 || x.f.sent[0].To != 15 {
		t.Fatal(x.f.sent, x.f.logs)
	}
}
