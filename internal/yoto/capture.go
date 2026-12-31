package yoto

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"time"
)

// Capture is a recorded MQTT message in the offline replay format.
type Capture struct {
	At      float64         `json:"at"` // Unix seconds with fraction
	Kind    Topic           `json:"kind"`
	Device  string          `json:"device"` // sanitised label, e.g. "dev-v3-1"
	Payload json.RawMessage `json:"payload"`
}

// Time returns when the message was recorded.
func (c Capture) Time() time.Time {
	sec, frac := math.Modf(c.At)
	return time.Unix(int64(sec), int64(frac*1e9)).UTC()
}

// KindMark identifies a recorder annotation. Its payload is a StepMark.
const KindMark Topic = "mark"

// StepMark is the payload of a KindMark capture. Phase is "start", "done" or "note".
type StepMark struct {
	Step  string `json:"step,omitempty"`
	Phase string `json:"phase"`
	Text  string `json:"text,omitempty"`
}

// maxCaptureLine bounds one JSONL line; real messages are under 2 KB.
const maxCaptureLine = 1 << 20

// ReadCaptures reads JSONL captures, one message per line. Blank lines are skipped.
func ReadCaptures(r io.Reader) ([]Capture, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxCaptureLine)
	var out []Capture
	for line := 1; sc.Scan(); line++ {
		b := sc.Bytes()
		if len(b) == 0 {
			continue
		}
		var c Capture
		if err := json.Unmarshal(b, &c); err != nil {
			return nil, fmt.Errorf("capture line %d: %w", line, err)
		}
		out = append(out, c)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read captures: %w", err)
	}
	return out, nil
}
