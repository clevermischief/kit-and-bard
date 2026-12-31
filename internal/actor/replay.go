package actor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"kitandbard/internal/yoto"
)

// Frame is a deterministic fleet snapshot at one capture receipt time.
type Frame struct {
	At      time.Time
	Players []Snapshot
}

// Replay walks bounded JSONL lines without sleeps, credentials or network I/O.
// Marks are skipped and responses promote connectivity only. The caller owns
// input/output and cancellation of any blocking I/O on those handles.
func Replay(ctx context.Context, input io.Reader, emit func(context.Context, Frame) error) error {
	if err := replayDependencies(input, emit); err != nil {
		return err
	}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 128*1024)
	states := make(map[string]State)
	var previous time.Time
	for line := 1; ; line++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !scanner.Scan() {
			break
		}
		if strings.TrimSpace(scanner.Text()) == "" {
			continue
		}
		frame, err := replayLine(scanner.Bytes(), states, previous)
		if err != nil {
			return fmt.Errorf("replay line %d: %w", line, err)
		}
		if frame == nil {
			continue
		}
		previous = frame.At
		if err := emit(ctx, *frame); err != nil {
			return err
		}
	}
	if scanner.Err() != nil {
		return errors.New("cannot read replay input")
	}
	return ctx.Err()
}

func replayDependencies(input io.Reader, emit func(context.Context, Frame) error) error {
	if input == nil || emit == nil {
		return errors.New("replay input and emitter required")
	}
	return nil
}

func replayLine(raw []byte, states map[string]State, previous time.Time) (*Frame, error) {
	var capture yoto.Capture
	if json.Unmarshal(raw, &capture) != nil {
		return nil, errors.New("invalid capture")
	}
	if capture.Kind == yoto.KindMark {
		return nil, nil
	}
	if err := validateCapture(capture); err != nil {
		return nil, err
	}
	at := capture.Time()
	if at.Before(previous) {
		return nil, errors.New("capture receipts are out of order")
	}
	packet, err := Decode(capture.Kind, capture.Payload)
	if err != nil {
		return nil, err
	}
	state, exists := states[capture.Device]
	if !exists {
		if len(states) >= 100 {
			return nil, errors.New("replay player limit exceeded")
		}
		state = New(Identity{ID: capture.Device, Name: capture.Device})
	}
	states[capture.Device] = Apply(state, packet, at)
	ids := make([]string, 0, len(states))
	for id := range states {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	frame := &Frame{At: at, Players: make([]Snapshot, 0, len(ids))}
	for _, id := range ids {
		frame.Players = append(frame.Players, Project(states[id], at))
	}
	return frame, nil
}

func validateCapture(capture yoto.Capture) error {
	if math.IsNaN(capture.At) || math.IsInf(capture.At, 0) || capture.At <= 0 || capture.At > 253402300799 {
		return errors.New("invalid capture time")
	}
	// Labels do not make titles/metadata safe to publish. The CLI is offline
	// analysis only; any shared fixture still needs an explicit privacy review.
	if !strings.HasPrefix(capture.Device, "dev-") || len(capture.Device) > 128 || strings.ContainsAny(capture.Device, "\r\n\t") {
		return errors.New("capture needs pseudonymous device labels")
	}
	return nil
}
