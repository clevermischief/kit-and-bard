package actor

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

type fakeConnection struct {
	sent   chan string
	closed atomic.Bool
}

func (f *fakeConnection) Send(ctx context.Context, command yoto.Command) error {
	select {
	case f.sent <- command.Name:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeConnection) Close() { f.closed.Store(true) }

type dialedSession struct {
	connection *fakeConnection
	delivery   Delivery
}

type poolFixture struct {
	mu      sync.Mutex
	status  string
	players []Snapshot
	dialed  chan dialedSession
	account atomic.Value
}

func poolOptions() (*poolFixture, PoolOptions) {
	f := &poolFixture{dialed: make(chan dialedSession, 32)}
	f.account.Store("ok")
	return f, PoolOptions{
		Account: func(context.Context) (string, error) { return f.account.Load().(string), nil },
		Discover: func(context.Context) ([]Identity, error) {
			return []Identity{{ID: "invented", Name: "Shelf", Model: "minie"}}, nil
		},
		Dial: func(_ context.Context, _ Identity, delivery Delivery) (Connection, error) {
			conn := &fakeConnection{sent: make(chan string, 32)}
			f.dialed <- dialedSession{conn, delivery}
			return conn, nil
		},
		Publish: func(status string, players []Snapshot) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.status, f.players = status, players
		},
		Now: time.Now, Wait: waitFake, Jitter: func(time.Duration) time.Duration { return 0 },
		Logger: slog.New(slog.DiscardHandler),
	}
}

func waitFake(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func startPool(t *testing.T, opts PoolOptions) func() {
	t.Helper()
	p, err := NewPool(opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); p.Run(ctx) }()
	return func() { cancel(); <-done }
}

func (f *poolFixture) current(t *testing.T) Snapshot {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.players) != 1 {
		t.Fatalf("fleet = %s, %d players", f.status, len(f.players))
	}
	return f.players[0]
}

func TestLifecycleRetainedExpiryKeepaliveAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session := <-f.dialed
		assertCommands(t, session.connection, []string{"events/request", "status/request"})
		body := []byte(`{"status":{"batteryLevel":0,"cardInserted":1,"activeCard":"abc","playingStatus":5}}`)
		session.delivery.Packet(yoto.TopicStatus, body, true)
		synctest.Wait()
		if f.current(t).Connection != "unknown" {
			t.Fatal("retained state promoted online")
		}
		session.delivery.Packet(yoto.TopicStatus, body, false)
		synctest.Wait()
		if got := f.current(t); got.Connection != "online" || got.Battery == nil || *got.Battery != 0 || got.LastCardID != "abc" {
			t.Fatalf("bad projection: %+v", got)
		}
		time.Sleep(FreshFor + time.Second)
		synctest.Wait()
		if got := f.current(t); got.Connection != "offline" || got.Battery == nil || got.LastCardID != "abc" {
			t.Fatal("idle expiry did not reach consumer, or dropped the slower battery reading")
		}
		time.Sleep(yoto.ActivityEvery - FreshFor - time.Second)
		synctest.Wait()
		assertCommands(t, session.connection, []string{"events/request"})
		time.Sleep(5 * time.Second)
		synctest.Wait()
		assertCommands(t, session.connection, []string{"status/request"})
		stop()
		if !session.connection.closed.Load() {
			t.Fatal("cancellation leaked a connection")
		}
	})
}

func assertCommands(t *testing.T, conn *fakeConnection, want []string) {
	t.Helper()
	for _, command := range want {
		select {
		case got := <-conn.sent:
			if got != command {
				t.Fatalf("command = %s, want %s", got, command)
			}
		default:
			t.Fatalf("missing %s", command)
		}
	}
}

func TestReconnectGetsNewSessionAndSignInStopsAllPlayers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		first := <-f.dialed
		first.delivery.Packet(yoto.TopicEvents, []byte(`{"cardId":"abc","cardInserted":1,"playingStatus":5}`), false)
		synctest.Wait()
		first.delivery.Lost()
		synctest.Wait()
		second := <-f.dialed
		if !first.connection.closed.Load() || f.current(t).Playback != "unknown" {
			t.Fatal("old connection/evidence survived reconnect")
		}
		f.account.Store("needs_sign_in")
		time.Sleep(time.Second)
		synctest.Wait()
		if !second.connection.closed.Load() {
			t.Fatal("account failure did not close sockets")
		}
		f.mu.Lock()
		if f.status != "needs_sign_in" || len(f.players) != 0 {
			t.Error("account failure retained private fleet")
		}
		f.mu.Unlock()
		f.account.Store("ok")
		time.Sleep(time.Second)
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		if len(f.dialed) != 1 {
			t.Fatal("sign-in recovery did not restart discovery")
		}
	})
}

func TestUnlinkedAndFailedDiscoveryDoNotInventEmptyFleet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		f.account.Store("not_linked")
		var discoveries int
		opts.Discover = func(context.Context) ([]Identity, error) { discoveries++; return nil, errors.New("offline") }
		stop := startPool(t, opts)
		defer stop()
		synctest.Wait()
		if discoveries != 0 || len(f.dialed) != 0 {
			t.Fatal("unlinked runtime contacted transport")
		}
		f.account.Store("ok")
		time.Sleep(time.Second)
		synctest.Wait()
		f.mu.Lock()
		if f.status == "ready" {
			t.Error("failed discovery invented a ready fleet")
		}
		f.mu.Unlock()
	})
}

func TestBackoffCapSaturates(t *testing.T) {
	for _, sample := range []struct {
		attempt int
		want    time.Duration
	}{
		{-1, time.Second}, {0, time.Second}, {1, 2 * time.Second}, {8, 256 * time.Second}, {9, 5 * time.Minute}, {999999, 5 * time.Minute},
	} {
		if got := BackoffCap(sample.attempt); got != sample.want {
			t.Fatalf("backoff(%d) = %v", sample.attempt, got)
		}
	}
}
