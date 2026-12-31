package actor

import (
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

// A card change asks for status (the slot and presence) once, and a player heard
// after a silence is asked for everything again, so a woken player's tile fills in
// without anyone pressing a control.
func TestEventsAskForStatusAndWakeAsksForEverything(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		stop := startPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session := <-f.dialed
		assertCommands(t, session.connection, []string{"events/request", "status/request"})

		session.delivery.Packet(yoto.TopicEvents, []byte(`{"cardId":"abc","playbackStatus":"playing"}`), false)
		synctest.Wait()
		assertCommands(t, session.connection, []string{"status/request"})

		// Within the spacing, and with nothing changed, nothing more is asked.
		session.delivery.Packet(yoto.TopicEvents, []byte(`{"cardId":"abc","playbackStatus":"paused"}`), false)
		session.delivery.Packet(yoto.TopicEvents, []byte(`{"position":12}`), false)
		synctest.Wait()
		assertNoCommand(t, session.connection)

		// Asleep, then woken with the same card: its first report starts a full refresh.
		time.Sleep(FreshFor + time.Second)
		session.delivery.Packet(yoto.TopicEvents, []byte(`{"position":13}`), false)
		synctest.Wait()
		assertCommands(t, session.connection, []string{"events/request", "status/request"})
	})
}

func assertNoCommand(t *testing.T, conn *fakeConnection) {
	t.Helper()
	select {
	case got := <-conn.sent:
		t.Fatalf("unexpected command %s", got)
	default:
	}
}
