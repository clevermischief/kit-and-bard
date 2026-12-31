package actor

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestSlotCardSurvivesPauseAndMissingRemovalButNotOffline(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := New(Identity{ID: "fixture"})
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1,"playingStatus":5}}`, at)
	equal(t, Project(s, at).SlotCardID, "CardA")
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"none","playbackStatus":"stopped"}`, at.Add(time.Second))
	equal(t, Project(s, at.Add(time.Second)).SlotCardID, "CardA")
	// Other reports keep the player online but do not renew active-card proof.
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":50}}`, at.Add(140*time.Second))
	view := Project(s, at.Add(151*time.Second))
	equal(t, view.SlotCardID, "CardA")
	equal(t, view.CardPresence, "unknown")
	equal(t, view.CardID, "")
	equal(t, Project(s, at.Add(290*time.Second)).SlotCardID, "")
	equal(t, Project(Disconnected(s), at.Add(141*time.Second)).SlotCardID, "")
	// A report after the offline window cannot revive the old slot card.
	s = receive(t, s, yoto.TopicStatus, `{"status":{"batteryLevel":49}}`, at.Add(300*time.Second))
	equal(t, Project(s, at.Add(300*time.Second)).SlotCardID, "")
}

func TestSlotUsesStatusNotSourceAndExplicitRemovalWins(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := New(Identity{ID: "fixture"})
	s = receive(t, s, yoto.TopicEvents, `{"cardId":"CardA","source":"card","playbackStatus":"playing"}`, at)
	equal(t, Project(s, at).SlotCardID, "")
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardA","cardInserted":1}}`, at.Add(time.Second))
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"CardB","cardInserted":1}}`, at.Add(2*time.Second))
	equal(t, Project(s, at.Add(2*time.Second)).SlotCardID, "CardB")
	for _, body := range []string{`{"status":{"activeCard":"Other","cardInserted":2}}`, `{"status":{"activeCard":"Daily","cardInserted":3}}`, `{"status":{"activeCard":"Alarm","cardInserted":4}}`} {
		s = receive(t, s, yoto.TopicStatus, body, at.Add(3*time.Second))
		equal(t, Project(s, at.Add(3*time.Second)).SlotCardID, "CardB")
	}
	s = receive(t, Disconnected(s), yoto.TopicStatus, `{"status":{"batteryLevel":50}}`, at.Add(4*time.Second))
	equal(t, Project(s, at.Add(4*time.Second)).SlotCardID, "CardB")
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"none","cardInserted":0}}`, at.Add(5*time.Second))
	equal(t, Project(s, at.Add(5*time.Second)).SlotCardID, "")
}

func TestStopAndEmptySlotInEitherOrder(t *testing.T) {
	at := time.Unix(1800000000, 0)
	start := receive(t, New(Identity{ID: "test-mini", Model: "mini"}), yoto.TopicStatus, `{"status":{"activeCard":"demo","cardInserted":2,"playingStatus":5}}`, at)
	const empty = `{"status":{"activeCard":"none","cardInserted":0,"playingStatus":0}}`
	const stopped = `{"cardId":"none","playbackStatus":"stopped"}`
	for _, statusFirst := range []bool{false, true} {
		s := start
		for i := 0; i < 2; i++ {
			now := at.Add(time.Second + time.Duration(i)*100*time.Millisecond)
			if (i == 0) == statusFirst {
				s = receive(t, s, yoto.TopicStatus, empty, now)
			} else {
				s = receive(t, s, yoto.TopicEvents, stopped, now)
			}
		}
		view := controlProjection(s, at.Add(35*time.Second), "session")
		if view.PlaybackControllable || view.CardID != "" || view.Playback != "stopped" || view.CardPresence != "none" {
			t.Errorf("status first=%t: playback=%s slot=%s active=%q controls=%t", statusFirst, view.Playback, view.CardPresence, view.CardID, view.PlaybackControllable)
		}
	}
}

func TestEmptyReportsNeverExtendOrInventEvidence(t *testing.T) {
	at := time.Unix(1800000000, 0)
	const empty = `{"status":{"activeCard":"none","cardInserted":0,"playingStatus":0}}`
	const stopped = `{"cardId":"none","playbackStatus":"stopped"}`
	start := New(Identity{ID: "test-mini"})
	event := receive(t, start, yoto.TopicEvents, stopped, at)
	equal(t, Project(event, at).CardPresence, "unknown")
	late := at.Add(FreshFor - time.Second)
	expired := at.Add(FreshFor + time.Second)
	status := receive(t, start, yoto.TopicStatus, empty, at)
	equal(t, Project(status, at).Playback, "unknown")
	equal(t, Project(receive(t, status, yoto.TopicEvents, stopped, late), expired).CardPresence, "unknown")
	equal(t, Project(receive(t, event, yoto.TopicStatus, empty, late), expired).Playback, "unknown")
	next := receive(t, status, yoto.TopicEvents, `{"cardId":"new","playbackStatus":"playing"}`, late)
	equal(t, Project(next, late).CardPresence, "unknown")
	equal(t, Project(Disconnected(status), at).CardPresence, "unknown")
}
