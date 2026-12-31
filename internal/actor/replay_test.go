package actor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func replayFixture(t *testing.T, path string) []Frame {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var frames []Frame
	err = Replay(t.Context(), f, func(_ context.Context, frame Frame) error { frames = append(frames, frame); return nil })
	if err != nil {
		t.Fatal(err)
	}
	return frames
}

func TestSyntheticReplayTransitionsAndStableSnapshots(t *testing.T) {
	frames := replayFixture(t, "testdata/transitions.jsonl")
	if len(frames) != 8 {
		t.Fatal(len(frames))
	}
	first, split, filled := frames[0].Players[0], frames[2].Players[0], frames[3].Players[0]
	equal(t, first.CardPresence, "physical")
	equal(t, split.TrackTitle, "Second track")
	equal(t, split.Duration, (*int64)(nil))
	equal(t, split.ChapterTitle, "")
	equal(t, filled.Duration, ptr(int64(180)))
	equal(t, filled.Position, ptr(int64(0)))
	equal(t, filled.ChapterTitle, "Second chapter")
	if frames[4].Players[1].CardPresence != "alarm" {
		t.Fatal("alarm classified as physical/remote card")
	}
	ack := frames[5].Players
	if ack[0].Connection != "online" || ack[0].Battery == nil || *ack[0].Battery != 50 || ack[0].CardID != "" || ack[1].Connection != "offline" {
		t.Fatal("ACK revived stale readings or other player")
	}
	last := frames[7].Players[0]
	if last.CardPresence != "remote" || last.Playback != "paused" || *last.Battery != 0 || !*last.Charging {
		t.Fatal("last state wrong", last)
	}
	if first.CardID != "sample-card-a" || *first.Battery != 50 {
		t.Fatal("later replay mutated older snapshots")
	}
	if a, b := jsonBytes(t, frames), jsonBytes(t, replayFixture(t, "testdata/transitions.jsonl")); !bytes.Equal(a, b) {
		t.Fatal("replay is nondeterministic")
	}
}

func jsonBytes(t *testing.T, value any) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRecordedCaptureReplayIsOfflineAndKeepsDevicesSeparate(t *testing.T) {
	frames := replayFixture(t, "../yoto/testdata/mqtt-messages.jsonl")
	if len(frames) != 1066 || len(frames[len(frames)-1].Players) != 2 {
		t.Fatal("not all messages replayed")
	}
	first := frames[0].Players[0]
	if first.Connection != "online" || first.Battery != nil || first.Playback != "unknown" || first.ObservedAt != 0 {
		t.Fatal("response assigned state", first)
	}
	second := frames[1].Players[0]
	if second.Playback != "stopped" || second.Volume == nil || *second.Volume != 50 {
		t.Fatal("event step volume or playback wrong")
	}
	last := frames[len(frames)-1].Players
	models := map[string]bool{}
	for _, p := range last {
		models[p.Player.Model] = true
	}
	if !models["v3"] || !models["minie"] {
		t.Fatal("device model isolation failed")
	}
}

func TestReplayBoundsOrderingCancellationAndSafeErrors(t *testing.T) {
	valid := `{"at":1800000000,"kind":"data/events","device":"dev-a","payload":{}}`
	for _, raw := range []string{
		`private malformed secret`, strings.Repeat("x", 131073),
		strings.Replace(valid, "dev-a", "raw-private-device-id", 1),
		strings.Replace(valid, "1800000000", "0", 1),
		strings.Replace(valid, "1800000000", "999999999999999", 1),
		valid + "\n" + strings.Replace(valid, "1800000000", "1799999999", 1),
	} {
		err := Replay(t.Context(), strings.NewReader(raw), func(context.Context, Frame) error { return nil })
		if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid input accepted/disclosed", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Replay(ctx, panicReader{}, func(context.Context, Frame) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	want := errors.New("emitter stopped")
	if err := Replay(t.Context(), strings.NewReader(valid), func(context.Context, Frame) error { return want }); !errors.Is(err, want) {
		t.Fatal(err)
	}
	if err := Replay(t.Context(), io.LimitReader(strings.NewReader(valid), 0), func(context.Context, Frame) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

type panicReader struct{}

func (panicReader) Read([]byte) (int, error) { panic("canceled replay read its input") }

func TestReplaySkipsMarkersAndCapsFleet(t *testing.T) {
	var input strings.Builder
	input.WriteString("\n" + `{"kind":"mark","payload":{"text":"private note"}}` + "\n")
	for i := range 101 {
		fmt.Fprintf(&input, "{\"at\":1800000000,\"kind\":\"data/events\",\"device\":\"dev-%03d\",\"payload\":{}}\n", i)
	}
	frames := 0
	err := Replay(t.Context(), strings.NewReader(input.String()), func(_ context.Context, frame Frame) error {
		frames++
		if len(frame.Players) > 100 {
			t.Fatal("fleet bound exceeded")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "player limit exceeded") || frames != 100 {
		t.Fatal("marks or fleet limit failed", frames, err)
	}
}
