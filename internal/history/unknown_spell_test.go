package history

import (
	"testing"

	"kitandbard/internal/actor"
)

// Activity split one play into many rows, a third of them 0 seconds long, whenever a player
// read "unknown" for a moment. An unknown spell now
// leaves the play open.
func TestAnUnknownSpellLeavesThePlayOpen(t *testing.T) {
	const start = int64(1_000_000)
	resume := PlayResumeWithin.Milliseconds()
	for _, tc := range []struct {
		name    string
		unknown actor.Snapshot
		back    func(actor.Snapshot) actor.Snapshot
		after   int64
		same    bool
	}{
		{name: "lapsed, same play", unknown: actor.Snapshot{Player: actor.Identity{ID: "p"}, Connection: "offline", Playback: "unknown"},
			after: resume - 1000, same: true},
		{name: "reported unknown, same play", unknown: withPlayback(report(start+5000), "unknown"), after: 10_000, same: true},
		{name: "too long", unknown: withPlayback(report(start+5000), "unknown"), after: resume},
		{name: "another track", unknown: withPlayback(report(start+5000), "unknown"), after: 10_000,
			back: func(v actor.Snapshot) actor.Snapshot { v.TrackKey = "other"; return v }},
		{name: "another start", unknown: withPlayback(report(start+5000), "unknown"), after: 10_000,
			back: func(v actor.Snapshot) actor.Snapshot { v.PlaybackStartedAt = start + 9000; return v }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := report(start)
			first.PlaybackStartedAt = start
			state, _ := advance(playerState{}, first, "first")
			state, rows := advance(state, tc.unknown, "unknown")
			if len(rows) != 0 {
				t.Fatal("an unknown moment wrote a row", rows)
			}
			back := report(start + tc.after)
			back.PlaybackStartedAt = start
			if tc.back != nil {
				back = tc.back(back)
			}
			_, rows = advance(state, back, "second")
			wantID, wantStart := "second", start+tc.after
			if tc.same {
				wantID, wantStart = "first", start
			}
			if len(rows) != 1 || rows[0].ID != wantID || rows[0].StartedAt != wantStart || rows[0].EndedAt != start+tc.after {
				t.Fatal(rows)
			}
		})
	}
}

// A play that stops during an unknown spell ends where it was last heard playing.
func TestAPlayStoppedDuringAnUnknownSpellEndsWhereItWasLastHeard(t *testing.T) {
	state, _ := advance(playerState{}, report(1_000_000), "first")
	state, _ = advance(state, report(1_005_000), "more")
	state, _ = advance(state, withPlayback(report(1_010_000), "unknown"), "unknown")
	state, rows := advance(state, withPlayback(report(1_060_000), "stopped"), "stopped")
	if len(rows) != 0 || state.entry.EndedAt != 1_005_000 {
		t.Fatal("a stop extended the play", rows, state.entry)
	}
	if _, rows = advance(state, report(1_070_000), "again"); len(rows) != 1 || rows[0].ID != "again" {
		t.Fatal("a play after a stop joined the old one", rows)
	}
}

func withPlayback(v actor.Snapshot, playback string) actor.Snapshot {
	v.Playback = playback
	return v
}
