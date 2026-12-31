package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/streams"
	"kitandbard/internal/streamwatch"
	"kitandbard/internal/yoto"
)

type streamsFake struct{ fresh bool }

func (*streamsFake) Icon(_ context.Context, card, chapter, track string) ([]byte, string, error) {
	if card != "CardA" || chapter != "c1" || track != "t1" {
		return nil, "", streams.ErrNoIcon
	}
	return []byte("\x89PNG\r\n\x1a\n"), "image/png", nil
}

func (f *streamsFake) Check(_ context.Context, card, chapter, track string, fresh bool) (streams.Status, error) {
	if card != "CardA" {
		return streams.Status{}, library.ErrCardMissing
	}
	if chapter != "c1" || track != "t1" {
		return streams.Status{}, streams.ErrNoStream
	}
	f.fresh = fresh
	return streams.Status{Checked: streams.Checked{Result: streams.Result{Status: "down", Reason: "timeout", Target: "https://private.example/a"}, CheckedAt: time.UnixMilli(1800000000000)}, HomeNetwork: true}, nil
}

func (*streamsFake) Listen(_ context.Context, card, chapter, track string) (streams.Listen, error) {
	if card != "CardA" || chapter != "c1" || track != "t1" {
		return streams.Listen{}, streams.ErrNoStream
	}
	return streams.Listen{URL: "https://radio.example/live", Inline: true}, nil
}

func TestCardStreamEndpointsUseKeysNeverAddresses(t *testing.T) {
	f, _, events := inspectorFixture(t, "none", nil)
	fake := &streamsFake{}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Library: &testLibrary{}, Inspector: &inspectorFake{}, Streams: fake}})
	if err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api/v1/cards/CardA/web-icon?chapter=c1&track=t1", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !strings.Contains(w.Header().Get("Cache-Control"), "max-age=300") {
		t.Fatalf("web icon = %d %v", w.Code, w.Header())
	}
	if w := f.request(t, "GET", "/api/v1/cards/CardA/web-icon?chapter=c1&track=t2", ""); w.Code != 404 {
		t.Fatal("missing web icon was not a 404")
	}
	assertStreamCheck(t, f, fake)
	w = f.request(t, "POST", "/api/v1/cards/CardA/streams/listen", `{"chapter_key":"c1","track_key":"t1"}`)
	var listen StreamListen
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &listen) != nil || listen.URL != "https://radio.example/live" || !listen.Inline || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("listen = %d %s", w.Code, w.Body)
	}
}

func assertStreamCheck(t *testing.T, f *accountFixture, fake *streamsFake) {
	t.Helper()
	w := f.request(t, "POST", "/api/v1/cards/CardA/streams/check", `{"chapter_key":"c1","track_key":"t1","fresh":true}`)
	var status StreamStatus
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &status) != nil || status.Status != "down" || status.Reason != "timeout" || !status.HomeNetwork || status.CheckedAt != 1800000000000 || !fake.fresh {
		t.Fatalf("check = %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "private.example") {
		t.Fatal("check response leaked an address")
	}
	if w := f.request(t, "POST", "/api/v1/cards/CardA/streams/check", `{"chapter_key":"c1","track_key":"t1","url":"http://169.254.169.254/"}`); w.Code != 400 {
		t.Fatal("request-supplied address accepted")
	}
	if w := f.request(t, "POST", "/api/v1/cards/CardA/streams/check", `{"chapter_key":"c1","track_key":"t2"}`); w.Code != 404 {
		t.Fatal("non-stream track checked")
	}
	if w := f.request(t, "POST", "/api/v1/cards/Other/streams/check", `{"chapter_key":"c1","track_key":"t1"}`); w.Code != 404 {
		t.Fatal("foreign card checked")
	}
}

func TestWebIconPathEscapesKeys(t *testing.T) {
	if got := WebIconPath("CardA", "c 1&x", ""); got != "/api/v1/cards/CardA/web-icon?chapter=c+1%26x" {
		t.Fatal(got)
	}
	if got := WebIconPath("CardA", "c1", "t1"); got != "/api/v1/cards/CardA/web-icon?chapter=c1&track=t1" {
		t.Fatal(got)
	}
}

func TestDecoratePlayerUsesWebIconPathForStreams(t *testing.T) {
	presentation := &yoto.CardPresentation{Icons: map[[2]string]string{{"c1", "t1"}: "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh"},
		WebIcons: map[[2]string]bool{{"c1", "t1"}: true}, Streams: map[[2]string]bool{{"c1", "t1"}: true}}
	snapshot := actor.Snapshot{Connection: "online", CardID: "CardA", ChapterKey: "c1", TrackKey: "t1"}
	var view PlayerView
	DecoratePlayer(&view, snapshot, map[string]*yoto.CardPresentation{"CardA": presentation})
	if view.IconURL != "/api/v1/cards/CardA/web-icon?chapter=c1&track=t1" || !view.Stream {
		t.Fatalf("view = %q stream=%v", view.IconURL, view.Stream)
	}
	snapshot.TrackKey = "t2"
	view = PlayerView{}
	DecoratePlayer(&view, snapshot, map[string]*yoto.CardPresentation{"CardA": presentation})
	if view.Stream || view.IconURL != "" {
		t.Fatalf("non-stream track = %q stream=%v", view.IconURL, view.Stream)
	}
}

type limitsFake struct{ minutes map[string]int }

func (f *limitsFake) Limit(card string) int { return f.minutes[card] }
func (f *limitsFake) SetLimit(_ context.Context, card string, minutes int) error {
	if minutes != 0 && (minutes < streamwatch.MinMinutes || minutes > streamwatch.MaxMinutes) {
		return streamwatch.ErrInvalidLimit
	}
	f.minutes[card] = minutes
	return nil
}

func TestStreamLimitEndpoints(t *testing.T) {
	f, _, events := inspectorFixture(t, "none", nil)
	limits := &limitsFake{minutes: map[string]int{}}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Library: &testLibrary{}, StreamLimits: limits}})
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "GET", "/api/v1/cards/CardA/stream-limit", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"minutes":0}` {
		t.Fatalf("default limit = %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/cards/CardA/stream-limit", `{"minutes":30}`); w.Code != 200 || limits.minutes["CardA"] != 30 {
		t.Fatalf("set limit = %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/cards/CardA/stream-limit", `{"minutes":1}`); w.Code != 400 {
		t.Fatal("out-of-range limit accepted")
	}
	if w := f.request(t, "PUT", "/api/v1/cards/bad-id/stream-limit", `{"minutes":30}`); w.Code != 404 {
		t.Fatal("invalid card accepted")
	}
}

func (*streamsFake) Summary(_ context.Context, refs []streams.Ref, check bool) []streams.TrackStatus {
	results := make([]streams.TrackStatus, len(refs))
	for i, ref := range refs {
		results[i].Ref = ref
		if ref.Track == "t1" || check {
			results[i].Known, results[i].CheckedAt = true, time.UnixMilli(1800000000000)
			results[i].Status.Status = "up"
			if ref.Card == "CardB" {
				results[i].Status.Status = "down"
			}
		}
	}
	return results
}

type indexedLibrary struct{ testLibrary }

func (*indexedLibrary) StreamTracks(context.Context) ([]library.StreamRef, error) {
	return []library.StreamRef{{Card: "CardA", Chapter: "c1", Track: "t1"}, {Card: "CardA", Chapter: "c1", Track: "t2"}, {Card: "CardB", Chapter: "c1", Track: "t1"}}, nil
}

type playsFake struct{}

func (playsFake) Last(card, _, track string) time.Time {
	if card == "CardA" && track == "t1" {
		return time.UnixMilli(1790000000000)
	}
	return time.Time{}
}

func TestLibraryStreamsSummarisesPerCard(t *testing.T) {
	f, _, events := inspectorFixture(t, "none", nil)
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Library: &indexedLibrary{}, Streams: &streamsFake{}, StreamPlays: playsFake{}}})
	if err != nil {
		t.Fatal(err)
	}
	var report LibraryStreams
	w := f.request(t, "GET", "/api/v1/library/streams", "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || len(report.Cards) != 2 {
		t.Fatalf("summary = %d %s", w.Code, w.Body)
	}
	assertStreamHealth(t, report)
	w = f.request(t, "POST", "/api/v1/library/streams/check", "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || report.Cards[0].Unchecked != 0 {
		t.Fatalf("check all = %d %s", w.Code, w.Body)
	}
}

func assertStreamHealth(t *testing.T, report LibraryStreams) {
	t.Helper()
	a, b := report.Cards[0], report.Cards[1]
	if a.CardID != "CardA" || a.Streams != 2 || a.Unchecked != 1 || a.Problems != 0 || a.PlayedAt != 1790000000000 || a.CheckedAt != 1800000000000 {
		t.Fatalf("card A = %+v", a)
	}
	if b.CardID != "CardB" || b.Problems != 1 || b.PlayedAt != 0 {
		t.Fatalf("card B = %+v", b)
	}
}
