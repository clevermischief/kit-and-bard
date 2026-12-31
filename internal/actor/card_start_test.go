package actor

import (
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

func TestCardStartRequiresSessionEvidenceWithoutRequiringAnActiveCard(t *testing.T) {
	at := time.Unix(1800000000, 0)
	s := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"batteryLevel":50,"cardInserted":0}}`, at)
	view := controlProjection(s, at, "session")
	request := ControlRequest{Action: "card_start", Revision: view.ControlRevision, Start: &yoto.CardSelection{CardID: "CardA", ChapterKey: "random-chapter", TrackKey: "random-track", Revision: strings.Repeat("a", 64)}}
	command, err := PlanControl(view, request)
	if err != nil || command.Name != "card/start" {
		t.Fatal("empty online player could not start library card", err)
	}
	view = controlProjection(s, at.Add(2*time.Minute), "session")
	if _, err := PlanControl(view, request); err != nil {
		t.Fatal("quiet player refused start", err)
	}
	s = receive(t, s, yoto.TopicStatus, `{"status":{"activeCard":"AlarmA","cardInserted":4,"playingStatus":5}}`, at.Add(time.Second))
	if controlProjection(s, at.Add(time.Second), "session").CardStartControllable {
		t.Fatal("alarm enabled library start")
	}
	request.Start.TrackKey = ""
	if ValidControlRequest(request) {
		t.Fatal("chapter without track admitted")
	}
}

func TestEmptySlotStatusDistinguishesAnIdlePlayerFromAnUnknownOne(t *testing.T) {
	at := time.Unix(1800000000, 0)
	state := receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"activeCard":"none","cardInserted":0,"playingStatus":0}}`, at)
	view := controlProjection(state, at, "session")
	if view.CardPresence != "none" || view.Playback != "unknown" || view.PlaybackControllable || !view.CardStartControllable {
		t.Fatalf("empty slot must allow an explicit start without granting resume: %+v", view)
	}
	state = receive(t, New(Identity{}), yoto.TopicStatus, `{"status":{"batteryLevel":50}}`, at)
	if controlProjection(state, at, "session").CardPresence != "unknown" {
		t.Fatal("battery report became evidence of an empty slot")
	}
}

func TestCardStartUsesActorDispatchGuardAndNeverReplays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := poolOptions()
		var allowed atomic.Bool
		allowed.Store(true)
		opts.AllowStart = func(yoto.CardSelection) bool { return allowed.Load() }
		connections := instrumentCommands(&opts)
		pool, stop := startControlPool(t, opts)
		defer stop()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		session, conn := <-f.dialed, <-connections
		reportControls(session)
		synctest.Wait()
		request := ControlRequest{Action: "card_start", Revision: f.current(t).ControlRevision, Start: &yoto.CardSelection{CardID: "CardB", ChapterKey: "chapter", TrackKey: "track", Revision: strings.Repeat("a", 64)}}
		allowed.Store(false)
		if err := pool.Command(t.Context(), "invented", request); !errors.Is(err, ErrControlChanged) {
			t.Fatal("revoked library selection dispatched")
		}
		allowed.Store(true)
		if err := pool.Command(t.Context(), "invented", request); err != nil {
			t.Fatal(err)
		}
		command := <-conn.mutations
		body, err := command.Payload()
		var payload map[string]any
		if err != nil || json.Unmarshal(body, &payload) != nil || payload["uri"] != "https://yoto.io/CardB" || payload["chapterKey"] != "chapter" || payload["trackKey"] != "track" {
			t.Fatal("wrong start payload")
		}
		if f.current(t).CardID != "CardA" {
			t.Fatal("broker receipt claimed new card")
		}
		if err := pool.Command(t.Context(), "invented", request); !errors.Is(err, ErrControlChanged) {
			t.Fatal("double click replayed")
		}
		if len(conn.mutations) != 0 {
			t.Fatal("rejected request reached connection")
		}
	})
}

// Only a card start names the child a jukebox chose.
func TestOnlyACardStartNamesAListener(t *testing.T) {
	start := ControlRequest{Action: "card_start", Revision: strings.Repeat("b", 64), Listener: 3,
		Start: &yoto.CardSelection{CardID: "CardA", Revision: strings.Repeat("a", 64)}}
	if !ValidControlRequest(start) {
		t.Fatal("card start with a listener refused")
	}
	start.Listener = -1
	if ValidControlRequest(start) {
		t.Fatal("negative listener admitted")
	}
	if ValidControlRequest(ControlRequest{Action: "pause", Revision: strings.Repeat("b", 64), Listener: 3}) {
		t.Fatal("pause with a listener admitted")
	}
}
