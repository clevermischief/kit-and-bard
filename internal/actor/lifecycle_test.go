package actor

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

func TestReconnectBackoffResetsOnlyAfterHealthyMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		caps := make(chan time.Duration, 16)
		opts.Jitter = func(capDelay time.Duration) time.Duration { caps <- capDelay; return capDelay }
		dial := opts.Dial
		attempts := 0
		opts.Dial = func(ctx context.Context, identity Identity, delivery Delivery) (Connection, error) {
			attempts++
			if attempts <= 2 {
				return nil, errors.New("fake connection failed")
			}
			return dial(ctx, identity, delivery)
		}
		stop := startPool(t, opts)
		defer stop()
		synctest.Wait()
		assertDelay(t, caps, 200*time.Millisecond)
		time.Sleep(250 * time.Millisecond)
		synctest.Wait()
		assertDelay(t, caps, time.Second)
		time.Sleep(time.Second)
		synctest.Wait()
		assertDelay(t, caps, 2*time.Second)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		(<-f.dialed).delivery.Lost()
		synctest.Wait()
		assertDelay(t, caps, 4*time.Second)
		time.Sleep(4 * time.Second)
		synctest.Wait()
		healthy := <-f.dialed
		time.Sleep(time.Minute)
		healthy.delivery.Lost()
		synctest.Wait()
		assertDelay(t, caps, time.Second)
	})
}

type gatedConnection struct {
	*fakeConnection
	gate <-chan struct{}
}

func (f *gatedConnection) Send(ctx context.Context, command yoto.Command) error {
	select {
	case <-f.gate:
		return f.fakeConnection.Send(ctx, command)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestInboxOverflowAbandonsSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		dial := opts.Dial
		gate := make(chan struct{})
		first := true
		opts.Dial = func(ctx context.Context, identity Identity, delivery Delivery) (Connection, error) {
			conn, err := dial(ctx, identity, delivery)
			if first {
				first = false
				return &gatedConnection{conn.(*fakeConnection), gate}, err
			}
			return conn, err
		}
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session := <-f.dialed
		for i := 0; i < 65; i++ {
			session.delivery.Packet(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":42}}`), false)
		}
		close(gate)
		synctest.Wait()
		if !session.connection.closed.Load() || len(f.dialed) != 1 {
			t.Fatal("overflow silently discarded a partial update without reconnecting")
		}
	})
}

func assertDelay(t *testing.T, caps <-chan time.Duration, want time.Duration) {
	t.Helper()
	select {
	case got := <-caps:
		if got != want {
			t.Fatalf("jitter cap = %v, want %v", got, want)
		}
	default:
		t.Fatal("missing jitter request")
	}
}

func TestStartupCapsConcurrentHandshakesAndCancelsQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, opts := poolOptions()
		opts.Discover = func(context.Context) ([]Identity, error) {
			players := make([]Identity, 50)
			for i := range players {
				players[i] = Identity{ID: fmt.Sprintf("invented-%d", i)}
			}
			return players, nil
		}
		var active, maximum atomic.Int32
		opts.Dial = func(ctx context.Context, _ Identity, _ Delivery) (Connection, error) {
			n := active.Add(1)
			defer active.Add(-1)
			for old := maximum.Load(); n > old; old = maximum.Load() {
				if maximum.CompareAndSwap(old, n) {
					break
				}
			}
			<-ctx.Done()
			return nil, ctx.Err()
		}
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if maximum.Load() != 20 || active.Load() != 20 {
			t.Fatalf("dial concurrency = %d active, %d maximum", active.Load(), maximum.Load())
		}
		stop()
		if active.Load() != 0 {
			t.Fatal("shutdown left blocked handshakes")
		}
	})
}

func TestDiscoveryReconcilesChangedAndRemovedPlayers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		var players atomic.Value
		players.Store([]Identity{{ID: "invented", Name: "Old name"}, {ID: "removed"}})
		opts.Discover = func(context.Context) ([]Identity, error) { return players.Load().([]Identity), nil }
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		first, removed := <-f.dialed, <-f.dialed
		players.Store([]Identity{{ID: "invented", Name: "New name"}})
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if !first.connection.closed.Load() || !removed.connection.closed.Load() {
			t.Fatal("reconciliation did not stop replaced sessions")
		}
		if f.current(t).Player.Name != "New name" {
			t.Fatal("discovery did not replace identity")
		}
	})
}

func TestDiscoveryRejectsAmbiguousPlayerIdentities(t *testing.T) {
	for _, players := range [][]Identity{
		{{ID: ""}}, {{ID: "device/+"}}, {{ID: "a"}, {ID: "a"}}, make([]Identity, 101),
	} {
		if validIdentities(players) {
			t.Fatal("accepted unsafe discovery response")
		}
	}
}

func TestAccountFailureInterruptsSlowRediscovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		discover := opts.Discover
		started, canceled := make(chan struct{}), make(chan struct{})
		calls := 0
		opts.Discover = func(ctx context.Context) ([]Identity, error) {
			calls++
			if calls == 1 {
				return discover(ctx)
			}
			close(started)
			<-ctx.Done()
			close(canceled)
			return nil, ctx.Err()
		}
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session := <-f.dialed
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		<-started
		f.account.Store("needs_sign_in")
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case <-canceled:
		default:
			t.Fatal("slow discovery blocked account cancellation")
		}
		if !session.connection.closed.Load() {
			t.Fatal("slow discovery kept an old session alive")
		}
	})
}

func TestExplicitSignInReplacesExistingSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		var version atomic.Uint64
		opts.AccountVersion = version.Load
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		previous := <-f.dialed
		version.Add(1)
		time.Sleep(time.Second)
		synctest.Wait()
		if !previous.connection.closed.Load() || len(f.dialed) != 1 {
			t.Fatal("explicit sign-in kept old account sessions until scheduled discovery")
		}
	})
}
