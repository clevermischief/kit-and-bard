package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

type navigationInspector struct {
	afterDetail func()
	detail      yoto.CardDetail
}

func (f *navigationInspector) Detail(context.Context, string) (yoto.CardDetail, error) {
	if f.afterDetail != nil {
		f.afterDetail()
	}
	return f.detail, nil
}
func (*navigationInspector) ValidateSelection(context.Context, yoto.CardSelection) error { return nil }
func (*navigationInspector) AllowStart(yoto.CardSelection) bool                          { return true }

func navigationFixture(t *testing.T, command PlayerCommander) (*accountFixture, *navigationInspector, *PlayerEvents) {
	t.Helper()
	f, events := commandFixture(t, "none", command)
	length := int64(120)
	inspector := &navigationInspector{detail: yoto.CardDetail{Card: yoto.LibraryCard{ID: "CardA"}, ContentsAvailable: true, Revision: strings.Repeat("b", 64),
		Chapters: []yoto.CardChapter{{Key: "current", Tracks: []yoto.CardTrack{{Key: "one", Duration: &length}}}, {Key: "next", Tracks: []yoto.CardTrack{{Key: "first", Duration: &length}}}}}}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Commands: command, Inspector: inspector}})
	if err != nil {
		t.Fatal(err)
	}
	events.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: "invented", Connection: "online", Playback: "playing", CardPresence: "physical",
		ControlRevision: strings.Repeat("a", 64), PlaybackControllable: true, CardStartControllable: true, ActiveCardID: "CardA", ActiveChapterKey: "current", ActiveTrackKey: "one"}}})
	return f, inspector, events
}

func TestNavigationAPIResolvesTargetAndReturnsHandoffOnly(t *testing.T) {
	var calls atomic.Int32
	f, _, events := navigationFixture(t, commandFunc(func(ctx context.Context, id string, request actor.ControlRequest) error {
		calls.Add(1)
		assertNavigationDispatch(t, ctx, id, request)
		return nil
	}))
	w := f.request(t, "POST", "/api/v1/players/invented/navigate", controlBody("next"))
	var receipt PlayerNavigationReceipt
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &receipt) != nil || receipt.Status != "sent" || receipt.ChapterKey != "next" || receipt.TrackKey != "first" || receipt.Seconds != nil {
		t.Fatal(w.Code, w.Body)
	}
	if events.Current().Players[0].ActiveChapterKey != "current" || calls.Load() != 1 {
		t.Fatal("optimistic player state")
	}
}

func assertNavigationDispatch(t *testing.T, ctx context.Context, id string, request actor.ControlRequest) {
	t.Helper()
	if id != "invented" || request.Action != "card_navigate" || request.Revision != strings.Repeat("a", 64) || request.Start.ChapterKey != "next" || request.Start.TrackKey != "first" {
		t.Error(request)
	}
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 5*time.Second {
		t.Error("unbounded mutation")
	}
}

func TestNavigationAPIRejectsPhysicalChangeDuringPreparation(t *testing.T) {
	var calls atomic.Int32
	f, inspector, events := navigationFixture(t, commandFunc(func(context.Context, string, actor.ControlRequest) error { calls.Add(1); return nil }))
	inspector.afterDetail = func() { events.Publish(PlayerList{Status: "ready", Players: []PlayerView{}}) }
	if w := f.request(t, "POST", "/api/v1/players/invented/navigate", controlBody("next")); w.Code != 409 || calls.Load() != 0 {
		t.Fatal(w.Code, calls.Load())
	}
}

func TestNavigationAPISeeksZeroAndRejectsEndAndInvalidParameters(t *testing.T) {
	var calls atomic.Int32
	f, _, _ := navigationFixture(t, commandFunc(func(_ context.Context, _ string, r actor.ControlRequest) error {
		calls.Add(1)
		if r.Start.SecondsIn == nil || *r.Start.SecondsIn != 0 || r.Start.ChapterKey != "current" || r.Start.TrackKey != "one" {
			t.Error(r)
		}
		return nil
	}))
	zero := strings.TrimSuffix(controlBody("seek"), "}") + `,"seconds":0}`
	if w := f.request(t, "POST", "/api/v1/players/invented/navigate", zero); w.Code != 202 {
		t.Fatal(w.Code, w.Body)
	}
	for _, step := range []struct {
		body string
		code int
	}{
		{strings.Replace(zero, `"seconds":0`, `"seconds":120`, 1), 409},
		{controlBody("seek"), 400},
		{strings.Replace(zero, `"seconds":0`, `"seconds":-1`, 1), 400},
		{strings.Replace(zero, `"seconds":0`, `"seconds":1.5`, 1), 400},
		{strings.TrimSuffix(controlBody("next"), "}") + `,"chapter_key":"arbitrary"}`, 400},
	} {
		if w := f.request(t, "POST", "/api/v1/players/invented/navigate", step.body); w.Code != step.code {
			t.Fatal(step.body, w.Code, w.Body)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("invalid navigation published", calls.Load())
	}
	// At the card's first track, Previous restarts it.
	if w := f.request(t, "POST", "/api/v1/players/invented/navigate", controlBody("previous")); w.Code != 202 || !strings.Contains(w.Body.String(), `"seconds":0`) {
		t.Fatal(w.Code, w.Body)
	}
}

func TestNavigationKeepsHostOriginAndAdminProtection(t *testing.T) {
	f, _, _ := navigationFixture(t, commandFunc(func(context.Context, string, actor.ControlRequest) error {
		t.Error("untrusted mutation sent")
		return nil
	}))
	for _, address := range []string{"http://attacker.test/api/v1/players/invented/navigate", "http://example.com/api/v1/players/invented/navigate"} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", address, strings.NewReader(controlBody("next")))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://attacker.test")
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != 403 && w.Code != 421 {
			t.Fatal(w.Code)
		}
	}
	admin := testAccounts(t, "admin", "http://example.com")
	if w := admin.request(t, "POST", "/api/v1/players/invented/navigate", controlBody("next")); w.Code != 401 {
		t.Fatal(w.Code)
	}
}
