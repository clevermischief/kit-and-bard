package server

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
	"kitandbard/internal/yoto/mqttfake"
)

type brokerCommand struct {
	topic string
	body  string
}

func commandBrokerPool(t *testing.T, f *accountFixture, events *PlayerEvents) (*actor.Pool, *mqttfake.Broker, <-chan brokerCommand) {
	t.Helper()
	commands := make(chan brokerCommand, 64)
	broker := mqttfake.New(func(topic string, body []byte) { commands <- brokerCommand{topic, string(body)} })
	server := httptest.NewTLSServer(broker)
	t.Cleanup(server.Close)
	t.Cleanup(broker.DropConnections)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	pool, err := actor.NewPool(actor.PoolOptions{
		Account: f.vault.Inspect, Now: time.Now, Wait: waitPlayerTest,
		Jitter: func(time.Duration) time.Duration { return 0 }, Logger: slog.New(slog.DiscardHandler),
		CommandEpoch: "local-test", AllowControl: func(string) bool { return true },
		Discover: func(context.Context) ([]actor.Identity, error) {
			return []actor.Identity{{ID: "invented", Model: "minie"}}, nil
		},
		Dial: func(ctx context.Context, player actor.Identity, delivery actor.Delivery) (actor.Connection, error) {
			return yoto.DialPlayer(ctx, yoto.PlayerConnConfig{
				Broker: "wss://" + server.Listener.Addr().String() + "/mqtt", DeviceID: player.ID,
				ClientID: "KB_controls_local", Managed: true, RootCAs: roots,
				Topics:   []yoto.Topic{yoto.TopicEvents, yoto.TopicStatus, yoto.TopicResponse},
				Token:    func() (string, error) { return "fake-access", nil },
				OnPacket: delivery.Packet, OnLost: func(error) { delivery.Lost() },
			})
		},
		Publish: func(status string, snapshots []actor.Snapshot) {
			fleet := PlayerList{Status: status, Players: []PlayerView{}}
			for _, snapshot := range snapshots {
				fleet.Players = append(fleet.Players, ProjectPlayer(snapshot, nil))
			}
			events.Publish(fleet)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool, broker, commands
}

func awaitControlView(t *testing.T, ctx context.Context, events *PlayerEvents, playback string) PlayerView {
	t.Helper()
	for {
		fleet := events.Current()
		if len(fleet.Players) == 1 && fleet.Players[0].ControlRevision != "" && fleet.Players[0].Playback == playback {
			return fleet.Players[0]
		}
		if waitPlayerTest(ctx, time.Millisecond) != nil {
			t.Fatal("missing observed control state")
		}
	}
}

func takeBrokerCommand(t *testing.T, ctx context.Context, commands <-chan brokerCommand) brokerCommand {
	t.Helper()
	select {
	case command := <-commands:
		return command
	case <-ctx.Done():
		t.Fatal("missing broker command")
		return brokerCommand{}
	}
}

func TestHTTPControlsUseLocalWSSAndRequireObservedConfirmation(t *testing.T) {
	var pool *actor.Pool
	f, events := commandFixture(t, "none", commandFunc(func(ctx context.Context, id string, request actor.ControlRequest) error {
		return pool.Command(ctx, id, request)
	}))
	pool, broker, commands := commandBrokerPool(t, f, events)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan struct{})
	go func() { defer close(done); pool.Run(ctx) }()
	defer func() { cancel(); <-done }()
	takeBrokerCommand(t, ctx, commands)
	takeBrokerCommand(t, ctx, commands)
	broker.Publish("device/invented/data/status", []byte(`{"status":{"activeCard":"card-a","cardInserted":1,"playingStatus":5,"userVolume":50}}`))
	view := awaitControlView(t, ctx, events, "playing")
	body, err := json.Marshal(PlayerCommandRequest{Action: "pause", Revision: view.ControlRevision})
	if err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "POST", "/api/v1/players/invented/commands", string(body))
	if w.Code != 202 || events.Current().Players[0].Playback != "playing" {
		t.Fatal("handoff claimed player completion")
	}
	command := takeBrokerCommand(t, ctx, commands)
	if !strings.HasSuffix(command.topic, "/card/pause") {
		t.Fatalf("unexpected command %s", command.topic)
	}
	takeBrokerCommand(t, ctx, commands) // One read request follows the mutation.
	// A repeat before the player reports is sent again; the dashboard tracks it.
	if retry := f.request(t, "POST", "/api/v1/players/invented/commands", string(body)); retry.Code != 202 {
		t.Fatal("repeat before a report was refused")
	}
	if command := takeBrokerCommand(t, ctx, commands); !strings.HasSuffix(command.topic, "/card/pause") {
		t.Fatalf("unexpected repeat %s", command.topic)
	}
	takeBrokerCommand(t, ctx, commands)
	broker.Publish("device/invented/data/events", []byte(`{"playbackStatus":"paused"}`))
	paused := awaitControlView(t, ctx, events, "paused")
	if paused.ControlRevision == view.ControlRevision {
		t.Fatal("observed state did not rotate guard")
	}
	if f.calls.Load() != 0 {
		t.Fatal("local command integration contacted upstream")
	}
}
