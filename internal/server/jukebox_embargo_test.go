package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
)

const embargoedTitle = "Birthday surprise"

// An embargoed card never reaches a jukebox: not in its cards, chapters, covers or
// now-playing, and it cannot be played, even when the parent put it on the jukebox's list.
func TestJukeboxNeverShowsAnEmbargoedCard(t *testing.T) {
	var sent []actor.ControlRequest
	f, store, _ := keyFixture(t, "none", commandFunc(func(_ context.Context, _ string, request actor.ControlRequest) error {
		sent = append(sent, request)
		return nil
	}))
	pass := store.j.ArtPass()
	for _, all := range []bool{false, true} {
		store.j.AllCards, store.j.Cards = all, []string{"CardA", "CardH"}
		w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""})
		var state JukeboxState
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil {
			t.Fatal(w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), "CardH") || strings.Contains(w.Body.String(), embargoedTitle) || strings.Contains(w.Body.String(), strings.Repeat("e", 64)) {
			t.Fatal("an embargoed card reached the jukebox state", all, w.Body)
		}
		for _, call := range []heraldCall{
			{"GET", "/api/herald/v1/cards/CardH", "", keySecret, ""},
			{"GET", "/api/herald/v1/art/" + pass + "/" + strings.Repeat("e", 64), "", "", ""},
			{"POST", "/api/herald/v1/players/invented/commands", `{"action":"play","card_id":"CardH"}`, keySecret, ""},
		} {
			if w := heraldRequest(t, f, call); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), embargoedTitle) {
				t.Fatal("an embargoed card was reachable", all, call.path, w.Code, w.Body)
			}
		}
	}
	if len(sent) != 0 {
		t.Fatal("an embargoed card was sent to a player", sent)
	}
}

func TestJukeboxHidesAnEmbargoedCardThatIsPlaying(t *testing.T) {
	f, store, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	length, at := int64(300), int64(40)
	store.events.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: "invented", Name: "Purple", Connection: "online", Playback: "playing",
		ActiveCardID: "CardH", ActiveChapterKey: "01", ActiveTrackKey: "01", CardTitle: embargoedTitle, ChapterTitle: "Chapter of the surprise",
		TrackTitle: "Track of the surprise", Position: &at, Duration: &length}}})
	check := func(where, body string) {
		t.Helper()
		if strings.Contains(body, "CardH") || strings.Contains(body, "surprise") || strings.Contains(body, `"duration":300`) {
			t.Fatal("the jukebox showed what an embargoed card is", where, body)
		}
	}
	check("state", heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""}).Body.String())
	srv := httptest.NewServer(f.srv.Handler)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/herald/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "example.com"
	req.Header.Set("Authorization", "Bearer "+keySecret)
	response, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	event := readEvent(t, bufio.NewScanner(response.Body))
	if event.kind != "players" {
		t.Fatal("no players event", event)
	}
	check("events", event.data)
}
