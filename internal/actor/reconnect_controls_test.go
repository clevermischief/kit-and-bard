package actor

import (
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

// A response proves presence. Only data in this session may enable controls.
func TestReconnectNeedsNewControlEvidence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		_, stop := startControlPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		first := <-f.dialed
		reportControls(first)
		synctest.Wait()
		before := f.current(t)
		if before.VolumeStep == nil || !before.PlaybackControllable {
			t.Fatal("first session missing controls")
		}
		first.delivery.Lost()
		synctest.Wait()
		second := <-f.dialed
		second.delivery.Packet(yoto.TopicResponse, []byte(`{"status":{"events/request":"OK"}}`), false)
		synctest.Wait()
		checkReconnectedAck(t, before, f.current(t))
		second.delivery.Packet(yoto.TopicStatus, []byte(`{"status":{"batteryLevel":51}}`), false)
		synctest.Wait()
		partial := f.current(t)
		if partial.VolumeStep != nil || partial.PlaybackControllable {
			t.Error("battery-only report enabled old volume or playback")
		}
		reportControls(second)
		synctest.Wait()
		after := f.current(t)
		if after.ControlRevision == before.ControlRevision || !after.PlaybackControllable || after.VolumeStep == nil || *after.VolumeStep != 8 {
			t.Fatal("new status did not restore controls on a fresh revision")
		}
	})
}

// Run the actor clock for three days with one short burst of playback each hour.
// Inject a broker loss every four hours. This checks recovery, not the cause of
// the interruptions seen on real players.
func TestRepeatedSessionLossOverThreeDays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		_, stop := startControlPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session := <-f.dialed
		for hour := 1; hour <= 72; hour++ {
			reportControls(session)
			synctest.Wait()
			if !f.current(t).PlaybackControllable {
				t.Fatalf("hour %d: fresh report did not enable controls", hour)
			}
			checkQuietHour(t, session, f, hour)
			if hour%4 == 0 {
				reportControls(session)
				synctest.Wait()
				session.delivery.Lost()
				synctest.Wait()
				if !session.connection.closed.Load() || len(f.dialed) != 1 {
					t.Fatalf("hour %d: expected exactly one replacement", hour)
				}
				session = <-f.dialed
			}
		}
		reportControls(session)
		synctest.Wait()
		if !f.current(t).PlaybackControllable {
			t.Fatal("last session did not recover")
		}
	})
}

func checkMaintenance(t *testing.T, conn *fakeConnection) {
	t.Helper()
	counts := make(map[string]int)
	for len(conn.sent) > 0 {
		switch cmd := <-conn.sent; cmd {
		case "events/request", "status/request":
			counts[cmd]++
		default:
			t.Fatalf("unexpected command during recovery: %s", cmd)
		}
	}
	// In an hour we expect at least twelve requests of each kind.
	if counts["events/request"] < 12 || counts["status/request"] < 12 {
		t.Fatalf("maintenance traffic stopped: %v", counts)
	}
}

func checkReconnectedAck(t *testing.T, before, ack Snapshot) {
	t.Helper()
	if ack.Connection != "online" || !ack.CanRefresh || ack.LastUpdateAt != before.LastUpdateAt {
		t.Fatal("lost presence, manual refresh or historical data clock")
	}
	if ack.ControlRevision != "" || ack.CardStartControllable || ack.PlaybackControllable || ack.VolumeStep != nil {
		t.Errorf("ACK enabled controls: revision=%t start=%t transport=%t volume=%t",
			ack.ControlRevision != "", ack.CardStartControllable, ack.PlaybackControllable, ack.VolumeStep != nil)
	}
}

func checkQuietHour(t *testing.T, session dialedSession, f *poolFixture, hour int) {
	t.Helper()
	time.Sleep(time.Hour)
	synctest.Wait()
	if len(f.dialed) != 0 || session.connection.closed.Load() {
		t.Fatalf("hour %d: unexpected session replacement", hour)
	}
	if got := f.current(t); got.Connection != "offline" || got.PlaybackControllable {
		t.Fatalf("hour %d: silent player still active", hour)
	}
	checkMaintenance(t, session.connection)
}
