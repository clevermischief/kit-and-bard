package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kitandbard/internal/actor"
)

// Each open page or dashboard is one viewer; a new one hears the count at once.
func TestJukeboxCountsOpenPages(t *testing.T) {
	f, _, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	srv := httptest.NewServer(f.srv.Handler)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	open := func() *http.Response {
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
		return response
	}
	viewers := func(scanner *bufio.Scanner) int {
		event := readEvent(t, scanner)
		var players HeraldPlayersEvent
		if event.kind != "players" || json.Unmarshal([]byte(event.data), &players) != nil {
			t.Fatal("no players event", event)
		}
		return players.Viewers
	}
	first := open()
	defer func() { _ = first.Body.Close() }()
	if got := viewers(bufio.NewScanner(first.Body)); got != 1 {
		t.Fatal("one page", got)
	}
	second := open()
	defer func() { _ = second.Body.Close() }()
	if got := viewers(bufio.NewScanner(second.Body)); got != 2 {
		t.Fatal("two pages", got)
	}
}
