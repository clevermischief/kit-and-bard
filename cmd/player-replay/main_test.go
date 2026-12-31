package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestReplayCommandOfflineSummaryAndFrames(t *testing.T) {
	var output bytes.Buffer
	path := "../../internal/actor/testdata/transitions.jsonl"
	if err := run(t.Context(), []string{"-summary", path}, &output); err != nil {
		t.Fatal(err)
	}
	if output.String() != "{\"frames\":8,\"players\":2}\n" {
		t.Fatal(output.String())
	}
	output.Reset()
	if err := run(t.Context(), []string{path}, &output); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 8 {
		t.Fatal(len(lines))
	}
	var frame frameJSON
	if err := json.Unmarshal([]byte(lines[0]), &frame); err != nil {
		t.Fatal(err)
	}
	if frame.At != 1800000000000 || frame.Fleet.Status != "ready" || frame.Fleet.Players[0].CardPresence != "physical" {
		t.Fatal(frame)
	}
	if strings.Contains(output.String(), "sample-card-a") || strings.Contains(output.String(), "req_body") {
		t.Fatal("protocol payload reached replay export")
	}
}

func TestReplayCommandInputAndOutputErrorsAreSafe(t *testing.T) {
	for _, args := range [][]string{{}, {"-unknown"}, {"missing-private-path"}} {
		err := run(t.Context(), args, &bytes.Buffer{})
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal(err)
		}
	}
	err := run(t.Context(), []string{"../../internal/actor/testdata/transitions.jsonl"}, brokenWriter{})
	if err == nil || err.Error() != "cannot write replay output" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := run(ctx, []string{"missing-private-path"}, &bytes.Buffer{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("private output path") }
