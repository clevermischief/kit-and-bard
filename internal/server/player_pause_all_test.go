package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/actor"
)

func pausePlayer(id string) PlayerView {
	return PlayerView{ID: id, Connection: "online", Playback: "playing", CardPresence: "physical", PlaybackControllable: true, ControlRevision: strings.Repeat("a", 64)}
}

func pauseBody(t *testing.T, players []PlayerView) string {
	t.Helper()
	input := PlayerPauseRequest{Players: []PlayerPauseTarget{}}
	for _, player := range players {
		input.Players = append(input.Players, PlayerPauseTarget{ID: player.ID, Revision: player.ControlRevision})
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func pauseResults(t *testing.T, w *httptest.ResponseRecorder) []PlayerPauseResult {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("pause-all returned %d", w.Code)
	}
	var response PlayerPauseResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response.Players
}

func TestPauseAllMixedOutcomesNeverClaimCompletionOrLeakErrors(t *testing.T) {
	var mu sync.Mutex
	calls := make(map[string]int)
	f, events := commandFixture(t, "none", commandFunc(func(_ context.Context, id string, request actor.ControlRequest) error {
		mu.Lock()
		calls[id]++
		mu.Unlock()
		if request.Action != "pause" || request.Revision != strings.Repeat("a", 64) {
			t.Error("wrong batch command")
		}
		switch id {
		case "uncertain":
			return errors.New("private-broker-token")
		case "changed":
			return actor.ErrControlChanged
		}
		return nil
	}))
	players := []PlayerView{pausePlayer("sent"), pausePlayer("uncertain"), pausePlayer("changed"), pausePlayer("offline"), pausePlayer("paused"), pausePlayer("alarm"), pausePlayer("stale")}
	players[3].Connection, players[4].Playback, players[5].CardPresence = "offline", "paused", "alarm"
	events.Publish(PlayerList{Status: "ready", Players: players})
	requested := append([]PlayerView{}, players...)
	requested[6].ControlRevision = strings.Repeat("b", 64)
	requested = append(requested, pausePlayer("hidden"))
	w := f.request(t, "POST", "/api/v1/players/pause-all", pauseBody(t, requested))
	results := pauseResults(t, w)
	want := []string{"sent", "unconfirmed", "changed", "skipped", "skipped", "skipped", "changed", "unavailable"}
	for i, result := range results {
		if result.ID != requested[i].ID || result.Status != want[i] {
			t.Fatalf("wrong result %d: %+v", i, result)
		}
	}
	if len(calls) != 3 || calls["sent"] != 1 || calls["uncertain"] != 1 || calls["changed"] != 1 {
		t.Fatal("batch dispatched excluded players or retried")
	}
	if strings.Contains(w.Body.String(), "private-broker") || events.Current().Players[0].Playback != "playing" || f.calls.Load() != 0 {
		t.Fatal("batch leaked errors, invented completion or contacted account API")
	}
}

func TestPauseAllValidationAndAccessGuardsDispatchNothing(t *testing.T) {
	var calls atomic.Int32
	commander := commandFunc(func(context.Context, string, actor.ControlRequest) error { calls.Add(1); return nil })
	f, _ := commandFixture(t, "none", commander)
	for _, body := range []string{`{}`, `{"players":[]}`, `{"players":[{"id":""}]}`, `{"players":[{"id":"a"},{"id":"a"}]}`, `{"players":[{"id":"a","control_revision":"bad"}]}`, `{"players":[{"id":"a","action":"stop"}]}`} {
		if w := f.request(t, "POST", "/api/v1/players/pause-all", body); w.Code != 400 {
			t.Fatal("invalid batch admitted")
		}
	}
	tooMany := make([]PlayerView, 101)
	for i := range tooMany {
		tooMany[i] = pausePlayer(fmt.Sprint(i))
	}
	if w := f.request(t, "POST", "/api/v1/players/pause-all", pauseBody(t, tooMany)); w.Code != 400 {
		t.Fatal("oversized batch admitted")
	}
	body := pauseBody(t, []PlayerView{pausePlayer("invented")})
	for _, header := range []string{"Origin", "Content-Type", "Sec-Fetch-Site", "Host"} {
		req := httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com/api/v1/players/pause-all", strings.NewReader(body))
		req.Header.Set("Origin", "http://example.com")
		req.Header.Set("Content-Type", "application/json")
		switch header {
		case "Origin":
			req.Header.Set(header, "http://attacker.invalid")
		case "Content-Type":
			req.Header.Set(header, "text/plain")
		case "Sec-Fetch-Site":
			req.Header.Set(header, "cross-site")
		case "Host":
			req.Host = "attacker.invalid"
		}
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, req)
		if w.Code < 400 {
			t.Fatal("batch request guard bypassed")
		}
	}
	f, _ = commandFixture(t, "admin", commander)
	if w := f.request(t, "POST", "/api/v1/players/pause-all", body); w.Code != 401 {
		t.Fatal("batch bypassed administrator login")
	}
	if calls.Load() != 0 {
		t.Fatal("rejected batch dispatched")
	}
}

func TestPauseAllOwnsFourWorkersAndHonorsOneDeadline(t *testing.T) {
	var active, maximum, calls atomic.Int32
	f, events := commandFixture(t, "none", commandFunc(func(ctx context.Context, _ string, _ actor.ControlRequest) error {
		calls.Add(1)
		n := active.Add(1)
		defer active.Add(-1)
		recordPauseMaximum(&maximum, n)
		<-ctx.Done()
		return actor.ErrControlUncertain
	}))
	players := make([]PlayerView, 12)
	for i := range players {
		players[i] = pausePlayer(fmt.Sprint(i))
	}
	events.Publish(PlayerList{Status: "ready", Players: players})
	body := pauseBody(t, players)
	// Keep SQLite's background workers outside the virtual-time bubble.
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		results := pauseResults(t, f.request(t, "POST", "/api/v1/players/pause-all", body))
		if maximum.Load() != 4 || calls.Load() != 4 || active.Load() != 0 || time.Since(started) != 5*time.Second {
			t.Fatal("batch exceeded concurrency/deadline or left workers running")
		}
		uncertain := 0
		for _, result := range results {
			if result.Status == "unconfirmed" {
				uncertain++
			} else if result.Status != "not_sent" {
				t.Fatal("unstarted operation was claimed sent")
			}
		}
		if uncertain != 4 {
			t.Fatal("in-flight uncertainty was hidden")
		}
	})
}

func recordPauseMaximum(maximum *atomic.Int32, n int32) {
	for old := maximum.Load(); n > old; old = maximum.Load() {
		if maximum.CompareAndSwap(old, n) {
			return
		}
	}
}
