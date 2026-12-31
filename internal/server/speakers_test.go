package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/apikey"
	"kitandbard/internal/commandlog"
	"kitandbard/internal/library"
	"kitandbard/internal/streams"
)

const bridgeAddress = "https://bridge.example/s/AbCd1234"

// streamLibrary adds the stream tracks the library knows of.
type streamLibrary struct{ jukeboxLibrary }

func (streamLibrary) StreamTracks(context.Context) ([]library.StreamRef, error) {
	return []library.StreamRef{{Card: "CardA", Chapter: "current", Track: "one"}, {Card: "CardB", Chapter: "01", Track: "01"}}, nil
}

// streamAddresses is the saved address of each stream track.
type streamAddresses struct{ *streamsFake }

var savedStreams = map[streams.Ref]string{
	{Card: "CardA", Chapter: "current", Track: "one"}: bridgeAddress,
	{Card: "CardB", Chapter: "01", Track: "01"}:       bridgeAddress,
}

func (streamAddresses) Find(_ context.Context, refs []streams.Ref, raw string) []streams.Ref {
	found := []streams.Ref{}
	for _, ref := range refs {
		if savedStreams[ref] == raw {
			found = append(found, ref)
		}
	}
	return found
}

func (streamAddresses) Address(_ context.Context, card, chapter, track string) (string, error) {
	if raw, ok := savedStreams[streams.Ref{Card: card, Chapter: chapter, Track: track}]; ok {
		return raw, nil
	}
	return "", streams.ErrNoStream
}

func speakerFixture(t *testing.T) (*accountFixture, *fakeKeys, *[]actor.ControlRequest) {
	t.Helper()
	var mu sync.Mutex
	sent := []actor.ControlRequest{}
	f, store, _ := keyFixtureWith(t, "none", commandFunc(func(_ context.Context, _ string, r actor.ControlRequest) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, r)
		return nil
	}), func(o *AccountOptions) { o.Library, o.Streams = streamLibrary{}, streamAddresses{&streamsFake{}} })
	store.mu.Lock()
	store.j.Preset, store.j.Permissions = apikey.PresetSpeakerBridge, apikey.PresetPermissions(apikey.PresetSpeakerBridge)
	store.mu.Unlock()
	return f, store, &sent
}

// A speaker bridge names its stream, not a card: Herald starts the key's card that streams it.
func TestPlayStreamStartsTheKeysCardForTheAddress(t *testing.T) {
	f, store, sent := speakerFixture(t)
	path := "/api/herald/v1/players/invented/commands"
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"play_stream","stream_url":"` + bridgeAddress + `"}`, keySecret, ""}); w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body)
	}
	if len(*sent) != 1 || (*sent)[0].Action != "card_start" || (*sent)[0].Start.CardID != "CardA" || (*sent)[0].Start.ChapterKey != "current" || (*sent)[0].Start.TrackKey != "one" {
		t.Fatal("sent", *sent)
	}
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"play_stream","stream_url":"https://elsewhere.example/s/x"}`, keySecret, ""}); w.Code != http.StatusNotFound ||
		!strings.Contains(w.Body.String(), "no_card_for_stream") {
		t.Fatal("unknown address", w.Code, w.Body)
	}
	store.mu.Lock()
	store.j.AllCards = true // CardB streams the same address now that the key has every card
	store.mu.Unlock()
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"play_stream","stream_url":"` + bridgeAddress + `"}`, keySecret, ""}); w.Code != http.StatusConflict ||
		!strings.Contains(w.Body.String(), "stream_ambiguous") {
		t.Fatal("two cards", w.Code, w.Body)
	}
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"play_stream","stream_url":"` + bridgeAddress + `","card_id":"CardA"}`, keySecret, ""}); w.Code != http.StatusAccepted {
		t.Fatal("a named card settles it", w.Code, w.Body)
	}
	assertStreamLog(t, store.commands.list())
}

func assertStreamLog(t *testing.T, logged []commandlog.CommandEntry) {
	t.Helper()
	if len(logged) != 4 || logged[1].Detail.StreamHost != "elsewhere.example" || logged[1].Result != "no_card_for_stream" || logged[0].Source.Name != "Kitchen" {
		t.Fatal("log", logged)
	}
}

// A caller may ask not to interrupt. The refusal is logged and nothing reaches the player.
func TestSpeakerPlayHoldsBackOnlyWhenAsked(t *testing.T) {
	f, store, sent := speakerFixture(t)
	for _, call := range []struct {
		occupancy, want string
		status, sent    int
	}{
		{"if_idle", `{"error":"in_use"}`, http.StatusConflict, 0},
		{"sometimes", `{"error":"invalid_request"}`, http.StatusBadRequest, 0},
		{"takeover", `{"result":"sent"}`, http.StatusOK, 1},
	} {
		body := `{"stream_url":"` + bridgeAddress + `","occupancy":"` + call.occupancy + `"}`
		w := heraldRequest(t, f, heraldCall{"POST", "/api/herald/v1/speakers/invented/play", body, keySecret, ""})
		if w.Code != call.status || strings.TrimSpace(w.Body.String()) != call.want || len(*sent) != call.sent {
			t.Fatal(call.occupancy, w.Code, w.Body, *sent)
		}
	}
	if logged := store.commands.list(); len(logged) == 0 || logged[0].Result != "in_use" && logged[len(logged)-1].Result != "in_use" {
		t.Fatal("log", logged)
	}
}

// The speaker-controller contract, in its own words.
func TestSpeakerContract(t *testing.T) {
	f, _, sent := speakerFixture(t)
	w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/speakers", "", keySecret, ""})
	var list SpeakerList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Speakers) != 1 {
		t.Fatal(w.Code, w.Body)
	}
	if s := list.Speakers[0]; s.ID != "invented" || !s.Online || s.Playing != "stream" || s.StreamURL != bridgeAddress {
		t.Fatalf("speaker %+v", s)
	}
	for _, call := range []struct{ path, body, want string }{
		{"/api/herald/v1/speakers/invented/play", `{"stream_url":"` + bridgeAddress + `"}`, `{"result":"sent"}`},
		{"/api/herald/v1/speakers/invented/stop", `{}`, `{"result":"sent"}`},
		{"/api/herald/v1/speakers/invented/play", `{"stream_url":"https://elsewhere.example/s/x"}`, `{"error":"no_source"}`},
		{"/api/herald/v1/speakers/other/play", `{"stream_url":"` + bridgeAddress + `"}`, `{"error":"not_allowed"}`},
	} {
		w := heraldRequest(t, f, heraldCall{"POST", call.path, call.body, keySecret, ""})
		if strings.TrimSpace(w.Body.String()) != call.want {
			t.Fatal(call.path, call.body, w.Code, w.Body)
		}
	}
	if len(*sent) != 2 || (*sent)[1].Action != "stop" {
		t.Fatal("sent", *sent)
	}
}
