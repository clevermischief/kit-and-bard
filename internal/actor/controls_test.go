package actor

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

type commandConnection struct {
	*fakeConnection
	mutations chan yoto.Command
	gate      <-chan struct{}
}

func (c *commandConnection) Send(ctx context.Context, command yoto.Command) error {
	if strings.HasPrefix(command.Name, "card/") || command.Name == "volume/set" || command.Name == "sleep-timer/set" || command.Name == "ambients/set" {
		c.mutations <- command
		if c.gate != nil {
			select {
			case <-c.gate:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return c.fakeConnection.Send(ctx, command)
}

func instrumentCommands(opts *PoolOptions) <-chan *commandConnection {
	created := make(chan *commandConnection, 8)
	dial := opts.Dial
	opts.Dial = func(ctx context.Context, id Identity, delivery Delivery) (Connection, error) {
		connection, err := dial(ctx, id, delivery)
		if err != nil {
			return nil, err
		}
		wrapped := &commandConnection{fakeConnection: connection.(*fakeConnection), mutations: make(chan yoto.Command, 16)}
		created <- wrapped
		return wrapped, nil
	}
	return created
}

func startControlPool(t *testing.T, opts PoolOptions) (*Pool, func()) {
	t.Helper()
	opts.CommandEpoch = "invented-process"
	if opts.AllowControl == nil {
		opts.AllowControl = func(string) bool { return true }
	}
	pool, err := NewPool(opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); pool.Run(ctx) }()
	return pool, func() { cancel(); <-done }
}

func reportControls(session dialedSession) {
	session.delivery.Packet(yoto.TopicStatus, []byte(`{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":5,"userVolume":50}}`), false)
}

func TestUserCommandHandoffDoesNotConfirmOrReplayFromACK(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		connections := instrumentCommands(&opts)
		pool, stop := startControlPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session, conn := <-f.dialed, <-connections
		reportControls(session)
		synctest.Wait()
		before := f.current(t)
		request := ControlRequest{Action: "pause", Revision: before.ControlRevision}
		if err := pool.Command(t.Context(), "invented", request); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if (<-conn.mutations).Name != "card/pause" || f.current(t).Playback != "playing" {
			t.Fatal("send changed observed playback")
		}
		// A second tap before the player reports is sent too; the dashboard
		// tracks whether it registered.
		if err := pool.Command(t.Context(), "invented", request); err != nil {
			t.Fatal("repeat before a report was refused", err)
		}
		if (<-conn.mutations).Name != "card/pause" {
			t.Fatal("repeat was not sent once")
		}
		session.delivery.Packet(yoto.TopicResponse, []byte(`{"status":{"card-pause":"OK"}}`), false)
		synctest.Wait()
		if f.current(t).ControlRevision != before.ControlRevision || f.current(t).Playback != "playing" {
			t.Fatal("ACK pretended to be a player report")
		}
		if len(conn.mutations) != 0 {
			t.Fatal("ACK caused another command")
		}
	})
}

func TestQueuedChildChoiceAndHiddenPlayerRejectOldControls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		connections := instrumentCommands(&opts)
		var hidden atomic.Bool
		opts.AllowControl = func(string) bool { return !hidden.Load() }
		pool, stop := startControlPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session, conn := <-f.dialed, <-connections
		reportControls(session)
		synctest.Wait()
		old := f.current(t).ControlRevision
		session.delivery.Packet(yoto.TopicStatus, []byte(`{"status":{"activeCard":"CardB","cardInserted":1,"playingStatus":5,"userVolume":25}}`), false)
		if err := pool.Command(t.Context(), "invented", ControlRequest{Action: "pause", Revision: old}); !errors.Is(err, ErrControlChanged) {
			t.Fatal("queued physical choice lost to stale command")
		}
		synctest.Wait()
		hidden.Store(true)
		if err := pool.Command(t.Context(), "invented", ControlRequest{Action: "pause", Revision: f.current(t).ControlRevision}); !errors.Is(err, ErrControlUnavailable) {
			t.Fatal("hidden player was controlled")
		}
		if len(conn.mutations) != 0 {
			t.Fatal("rejected control was published")
		}
	})
}

func volumeSender(t *testing.T, pool *Pool, f *poolFixture, conn *commandConnection) func(action, want string) {
	return func(action, want string) {
		t.Helper()
		if err := pool.Command(t.Context(), "invented", ControlRequest{Action: action, Revision: f.current(t).ControlRevision}); err != nil {
			t.Fatal(err)
		}
		if payload, _ := (<-conn.mutations).Payload(); string(payload) != want {
			t.Fatalf("%s sent %s, want %s", action, payload, want)
		}
	}
}

func TestVolumeTapsAddUpAndRefreshIsThrottled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		connections := instrumentCommands(&opts)
		pool, stop := startControlPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session, conn := <-f.dialed, <-connections
		reportControls(session)
		synctest.Wait()
		sendVolume := volumeSender(t, pool, f, conn)
		sendVolume("volume_up", `{"volume":57}`) // one step above 8/16
		// A second tap before the player reports builds on the first target.
		sendVolume("volume_up", `{"volume":63}`)
		time.Sleep(2 * time.Minute)
		session.delivery.Packet(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":50}}`), false)
		synctest.Wait()
		if f.current(t).VolumeStep == nil {
			t.Fatal("a quiet player lost its volume")
		}
		sendVolume("volume_down", `{"volume":57}`)
		if err := pool.Command(t.Context(), "invented", ControlRequest{Action: "refresh"}); err != nil {
			t.Fatal(err)
		}
		if err := pool.Command(t.Context(), "invented", ControlRequest{Action: "refresh"}); !errors.Is(err, ErrControlBusy) {
			t.Fatal("refresh flood admitted")
		}
		if len(conn.mutations) != 0 {
			t.Fatal("checking state changed playback/volume")
		}
	})
}

func TestCanceledMutationIsUncertainAndNeverReplayedOnReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		connections := instrumentCommands(&opts)
		pool, stop := startControlPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session, conn := <-f.dialed, <-connections
		reportControls(session)
		synctest.Wait()
		gate := make(chan struct{})
		conn.gate = gate
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		result := make(chan error, 1)
		revision := f.current(t).ControlRevision
		go func() { result <- pool.Command(ctx, "invented", ControlRequest{Action: "pause", Revision: revision}) }()
		<-conn.mutations
		if err := pool.Command(t.Context(), "invented", ControlRequest{Action: "pause", Revision: revision}); !errors.Is(err, ErrControlBusy) {
			t.Fatal("concurrent mutation admitted")
		}
		cancel()
		synctest.Wait()
		if !errors.Is(<-result, ErrControlUncertain) || !conn.closed.Load() {
			t.Fatal("canceled in-flight mutation claimed success or kept its session")
		}
		next, nextConn := <-f.dialed, <-connections
		reportControls(next)
		synctest.Wait()
		if err := pool.Command(t.Context(), "invented", ControlRequest{Action: "pause", Revision: revision}); !errors.Is(err, ErrControlChanged) {
			t.Fatal("old-session guard accepted")
		}
		if len(nextConn.mutations) != 0 {
			t.Fatal("mutation replayed after reconnect")
		}
	})
}
