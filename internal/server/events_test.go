package server

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
	"kitandbard/internal/yoto/mqttfake"
)

func openEvents(t *testing.T, srv *httptest.Server, last string) (*http.Response, *bufio.Scanner) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "example.com"
	req.Header.Set("Last-Event-ID", last)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	response, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" ||
		response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("unexpected SSE headers: %d %v", response.StatusCode, response.Header)
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 512*1024)
	return response, scanner
}

func readEvent(t *testing.T, scanner *bufio.Scanner) playerEvent {
	t.Helper()
	var event playerEvent
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" && event.kind != "" {
			return event
		}
		if value, ok := strings.CutPrefix(line, "id: "); ok {
			event.id = value
		}
		if value, ok := strings.CutPrefix(line, "event: "); ok {
			event.kind = value
		}
		if value, ok := strings.CutPrefix(line, "data: "); ok {
			event.data = value
		}
	}
	t.Fatalf("stream ended before event: %v", scanner.Err())
	return event
}

func TestSSESnapshotResumeAndShutdown(t *testing.T) {
	b := testEvents(t)
	f := testAccounts(t, "none", "http://example.com", b)
	b.Publish(PlayerList{Status: "not_linked", Players: []PlayerView{}})
	srv := httptest.NewServer(f.srv.Handler)
	defer func() { b.Close(); srv.Close() }()
	response, scanner := openEvents(t, srv, "")
	first := readEvent(t, scanner)
	if first.kind != "snapshot" || first.data != `{"status":"not_linked","players":[]}` {
		t.Fatal("missing initial snapshot")
	}
	_ = response.Body.Close()
	resumedResponse, resumed := openEvents(t, srv, first.id)
	defer func() { _ = resumedResponse.Body.Close() }()
	if event := readEvent(t, resumed); event.id != first.id {
		t.Fatal("current resume must resend snapshot to restore disconnected UI")
	}
	b.Close()
	if event := readEvent(t, resumed); event.kind != "server-restarting" {
		t.Fatal("shutdown did not notify browser")
	}
	if f.calls.Load() != 0 {
		t.Fatal("stream contacted real account endpoints")
	}
}

func TestSSEUsesHostAndAdministratorBoundaries(t *testing.T) {
	for _, path := range []string{"/api/v1/events", "/api/v1/players"} {
		f := testAccounts(t, "admin", "http://example.com", testEvents(t))
		if w := f.request(t, "GET", path, ""); w.Code != 401 {
			t.Fatal("stream bypassed administrator boundary")
		}
		req := httptest.NewRequestWithContext(t.Context(), "GET", "http://attacker.invalid"+path, nil)
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, req)
		if w.Code != 421 {
			t.Fatal("stream bypassed Host boundary")
		}
	}
}

func TestLocalBrokerThroughActorToHTTPStream(t *testing.T) {
	b := testEvents(t)
	f := testAccounts(t, "none", "http://example.com", b)
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{
		AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0),
	}); err != nil {
		t.Fatal(err)
	}
	commands := make(chan string, 16)
	broker := mqttfake.New(func(topic string, _ []byte) { commands <- topic })
	mqttServer := httptest.NewTLSServer(broker)
	defer mqttServer.Close()
	defer broker.DropConnections()
	roots := x509.NewCertPool()
	roots.AddCert(mqttServer.Certificate())
	var tokens atomic.Int32
	pool, err := actor.NewPool(actor.PoolOptions{
		Account: f.vault.Inspect, Now: time.Now, Wait: waitPlayerTest,
		Jitter: func(time.Duration) time.Duration { return 0 }, Logger: slog.New(slog.DiscardHandler),
		Discover: func(context.Context) ([]actor.Identity, error) {
			return []actor.Identity{{ID: "invented", Name: "Shelf", Model: "minie"}}, nil
		},
		Dial: func(ctx context.Context, player actor.Identity, delivery actor.Delivery) (actor.Connection, error) {
			return yoto.DialPlayer(ctx, yoto.PlayerConnConfig{
				Broker: "wss://" + mqttServer.Listener.Addr().String() + "/mqtt", DeviceID: player.ID,
				ClientID: "KB_invented_local", Managed: true, RootCAs: roots,
				Topics:   []yoto.Topic{yoto.TopicEvents, yoto.TopicStatus, yoto.TopicResponse},
				Token:    func() (string, error) { tokens.Add(1); return "fake-access", nil },
				OnPacket: delivery.Packet, OnLost: func(error) { delivery.Lost() },
			})
		},
		Publish: func(status string, snapshots []actor.Snapshot) {
			fleet := PlayerList{Status: status, Players: []PlayerView{}}
			for _, snapshot := range snapshots {
				fleet.Players = append(fleet.Players, ProjectPlayer(snapshot, map[string]string{"abc": "Invented story"}))
			}
			b.Publish(fleet)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan struct{})
	go func() { defer close(done); pool.Run(ctx) }()
	defer func() { cancel(); <-done; b.Close() }()
	srv := httptest.NewServer(f.srv.Handler)
	defer func() { b.Close(); srv.Close() }()
	response, scanner := openEvents(t, srv, "")
	defer func() { _ = response.Body.Close() }()
	awaitCommand(t, ctx, commands)
	awaitCommand(t, ctx, commands)
	broker.Publish("device/invented/data/status", []byte(`{"status":{"batteryLevel":42,"activeCard":"abc","cardInserted":1,"playingStatus":5}}`))
	fleet := awaitConnection(t, scanner, "online")
	if fleet.Players[0].CardTitle != "Invented story" || *fleet.Players[0].Battery != 42 {
		t.Fatal("actor state was not delivered to browser contract")
	}
	broker.DropConnections()
	awaitConnection(t, scanner, "offline")
	awaitCommand(t, ctx, commands)
	awaitCommand(t, ctx, commands)
	if tokens.Load() != 2 {
		t.Fatal("reconnect did not acquire fresh credentials")
	}
	if err := f.store.RequireSignIn(ctx); err != nil {
		t.Fatal(err)
	}
	// Account gating terminates old private streams; the broker itself is also
	// emptied by the supervisor. New subscribers receive needs_sign_in only.
	for b.Current().Status != "needs_sign_in" || broker.Clients() != 0 {
		if waitPlayerTest(ctx, time.Millisecond) != nil {
			t.Fatal("sign-in failure did not stop actors")
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("fake integration contacted upstream")
	}
}

func awaitCommand(t *testing.T, ctx context.Context, commands <-chan string) {
	t.Helper()
	select {
	case <-commands:
	case <-ctx.Done():
		t.Fatal("missing fake-broker command")
	}
}

func awaitConnection(t *testing.T, scanner *bufio.Scanner, connection string) PlayerList {
	t.Helper()
	for {
		event := readEvent(t, scanner)
		var fleet PlayerList
		if err := json.Unmarshal([]byte(event.data), &fleet); err != nil {
			t.Fatal(err)
		}
		if len(fleet.Players) == 1 && fleet.Players[0].Connection == connection {
			return fleet
		}
	}
}

func waitPlayerTest(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
