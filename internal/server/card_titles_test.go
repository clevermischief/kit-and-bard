package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/cards"
	"kitandbard/internal/yoto"
)

func TestLocalCardMetadataReachesRESTAndSSEWithoutRefreshingReadings(t *testing.T) {
	events := testEvents(t)
	f := testAccounts(t, "none", "http://example.com", events)
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
	options, calls := titleTestOptions(t, f, events)
	resolver, err := cards.New(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); resolver.Run(ctx) }()
	defer func() { cancel(); <-done }()
	battery := int64(42)
	player := actor.Snapshot{Player: actor.Identity{ID: "invented", Name: "Shelf"}, Connection: "online", Playback: "playing", CardPresence: "physical",
		CardID: "CardA", LastCardID: "CardA", CardVersion: "v1", LastCardVersion: "v1", Battery: &battery, ObservedAt: 1800000000000}
	resolver.Update("ready", []actor.Snapshot{player}, false)
	srv := httptest.NewServer(f.srv.Handler)
	defer func() { events.Close(); srv.Close() }()
	response, scanner := openEvents(t, srv, "")
	defer func() { _ = response.Body.Close() }()
	for {
		event := readEvent(t, scanner)
		var fleet PlayerList
		if err := json.Unmarshal([]byte(event.data), &fleet); err != nil {
			t.Fatal(err)
		}
		if len(fleet.Players) == 1 && fleet.Players[0].CardTitle == "Invented story" {
			break
		}
	}
	assertResolvedTitle(t, f, "online", "Invented story")
	cancel()
	<-done
	restarted, err := cards.New(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	player.Connection, player.CardPresence, player.Playback, player.CardID = "unknown", "unknown", "unknown", ""
	restarted.Update("ready", []actor.Snapshot{player}, false)
	assertResolvedTitle(t, f, "unknown", "")
	if calls.Load() != 1 || f.calls.Load() != 0 {
		t.Fatal("cached title restoration contacted upstream or account endpoints")
	}
}

func assertResolvedTitle(t *testing.T, f *accountFixture, connection, current string) {
	t.Helper()
	w := f.request(t, "GET", "/api/v1/players", "")
	var fleet PlayerList
	if err := json.Unmarshal(w.Body.Bytes(), &fleet); err != nil || len(fleet.Players) != 1 {
		t.Fatal("missing projected player")
	}
	player := fleet.Players[0]
	if player.CardTitle != current || player.LastCard != "Invented story" || player.Connection != connection || player.ObservedAt != 1800000000000 || player.Battery == nil || *player.Battery != 42 {
		t.Fatal("title metadata changed telemetry, presence or card-history semantics")
	}
}

func titleTestOptions(t *testing.T, f *accountFixture, events *PlayerEvents) (cards.Options, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/card/CardA" {
			t.Error("unexpected metadata request path")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"card":{"cardId":"CardA","title":"Invented story","updatedAt":"v1","private":"not retained"}}`))
	}))
	t.Cleanup(upstream.Close)
	controls, err := yoto.NewControls(t.Context(), yoto.ControlOptions{Policy: yoto.DefaultPolicy(), Now: time.Now, Wait: waitPlayerTest,
		Jitter: func(time.Duration) time.Duration { return 0 }, Logger: slog.New(slog.DiscardHandler), Transport: upstream.Client().Transport})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := controls.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	api, err := controls.API("default", upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	options := cards.Options{Repository: f.store, Now: time.Now, Logger: slog.New(slog.DiscardHandler), AccountVersion: f.vault.AuthorizationVersion,
		Fetch: func(ctx context.Context, id string) (yoto.CardTitleInfo, error) {
			return api.CardTitle(ctx, "fake-access", id)
		},
		Publish: func(fleet cards.Fleet) {
			report := PlayerList{Status: fleet.Status, Players: []PlayerView{}}
			for _, snapshot := range fleet.Players {
				report.Players = append(report.Players, ProjectPlayer(snapshot, fleet.Titles))
			}
			if fleet.Replace {
				events.Replace(report)
			} else {
				events.Publish(report)
			}
		}}

	return options, &calls
}
