package history

import (
	"kitandbard/internal/actor"
	"testing"
)

func report(at int64) actor.Snapshot {
	return actor.Snapshot{Player: actor.Identity{ID: "p"}, Connection: "online", Playback: "playing",
		CardID: "card", ChapterKey: "chapter", TrackKey: "track", PlaybackObservedAt: at}
}

func TestOnlyPlaybackReportsExtendAPlay(t *testing.T) {
	v := report(1000000)
	state, rows := advance(playerState{}, v, "first")
	if len(rows) != 1 || rows[0].StartedAt != rows[0].EndedAt {
		t.Fatal(rows)
	}
	v.ObservedAt = 1050000 // Battery, volume or ACK does not advance playback.
	state, rows = advance(state, v, "duplicate")
	if len(rows) != 0 {
		t.Fatal("invented listening time", rows)
	}
	v.PlaybackObservedAt = 1060000
	state, rows = advance(state, v, "later")
	if len(rows) != 1 || rows[0].ID != "first" || rows[0].EndedAt != 1060000 {
		t.Fatal(rows)
	}
	v.Playback, v.PlaybackObservedAt = "paused", 1070000
	state, rows = advance(state, v, "pause")
	if len(rows) != 1 || rows[0].PausedAt != 1070000 || state.entry.EndedAt != 1060000 {
		t.Fatal("pause inferred extra time")
	}
	v.Playback, v.PlaybackObservedAt = "playing", 1080000
	_, rows = advance(state, v, "resume")
	if len(rows) != 1 || rows[0].ID != "resume" || rows[0].StartedAt != 1080000 || rows[0].ResumedAt != 1080000 {
		t.Fatal(rows)
	}
}

func TestDisconnectAndExpirySplitPlaysWithoutGapRows(t *testing.T) {
	for _, reason := range []string{"disconnect", "expiry", "silence"} {
		t.Run(reason, func(t *testing.T) {
			state, _ := advance(playerState{}, report(1000000), "play")
			if reason != "silence" {
				state = loseObservation(t, state, reason == "disconnect")
			}
			_, rows := advance(state, report(1200000), "reconnected")
			if len(rows) != 1 || rows[0].ID != "reconnected" || rows[0].StartedAt != 1200000 {
				t.Fatal("unobserved time was counted as playback", rows)
			}
		})
	}
}

func loseObservation(t *testing.T, state playerState, disconnect bool) playerState {
	t.Helper()
	v := report(1000000)
	if disconnect {
		v.Connection = "offline"
	} else {
		v.Playback, v.PlaybackObservedAt = "unknown", 0
	}
	state, rows := advance(state, v, "lost")
	if len(rows) != 0 {
		t.Fatal("recorded the unknown time", rows)
	}
	return state
}

func TestTrackChangesRewindsAndAlarms(t *testing.T) {
	for _, change := range []string{"card", "chapter", "track", "rewind", "alarm", "older"} {
		t.Run(change, func(t *testing.T) {
			v := report(1000000)
			pos := int64(30)
			v.Position = &pos
			state, _ := advance(playerState{}, v, "first")
			v.PlaybackObservedAt = 1010000
			switch change {
			case "card":
				v.CardID = "another"
			case "chapter":
				v.ChapterKey = "another"
			case "track":
				v.TrackKey = "another"
			case "rewind":
				position := int64(0)
				v.Position = &position
			case "alarm":
				v.CardPresence = "alarm"
			case "older":
				v.PlaybackObservedAt = 999999
			}
			_, rows := advance(state, v, "second")
			if noPlayExpected(change) {
				if len(rows) != 0 {
					t.Fatal(rows)
				}
				return
			}
			if len(rows) != 1 || rows[0].ID != "second" || rows[0].StartedAt != 1010000 {
				t.Fatal(rows)
			}
		})
	}
}

func noPlayExpected(change string) bool { return change == "alarm" || change == "older" }

// A moment with no card, like any unknown moment, leaves the play open.
func TestMissingCardHoldsThePlayAndExpiredTitlesStayHistorical(t *testing.T) {
	v := report(1000000)
	v.ChapterTitle = "Reported chapter"
	state, _ := advance(playerState{}, v, "first")
	v.PlaybackObservedAt = 1010000
	v.ChapterTitle = ""
	state, rows := advance(state, v, "later")
	if len(rows) != 1 || rows[0].ChapterTitle != "Reported chapter" {
		t.Fatal("expired title erased history", rows)
	}
	v.CardID = ""
	v.PlaybackObservedAt = 1020000
	state, rows = advance(state, v, "missing-card")
	if len(rows) != 0 {
		t.Fatal(rows)
	}
	v.CardID, v.PlaybackObservedAt = "card", 1030000
	if _, rows = advance(state, v, "next"); len(rows) != 1 || rows[0].ID != "first" || rows[0].EndedAt != 1030000 {
		t.Fatal("the play did not go on across the missing card", rows)
	}
}
