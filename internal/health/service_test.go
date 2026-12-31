package health

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestServicePublishesChangesAndAsksForEarlyRounds(t *testing.T) {
	now := start
	evidence := Evidence{Players: "ok", Round: Round{Enabled: true}}
	var published []Verdict
	requests := 0
	s, err := New(Options{Now: func() time.Time { return now }, Logger: slog.New(slog.DiscardHandler),
		Evidence: func(ctx context.Context) Evidence {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("evidence read without a deadline")
			}
			return evidence
		},
		Request: func(time.Time) bool { requests++; return true },
		Publish: func(v Verdict) { published = append(published, v) }})
	if err != nil {
		t.Fatal(err)
	}
	if s.Current().State != StateOK {
		t.Fatal("initial verdict is not ok")
	}
	s.step(t.Context())
	if len(published) != 0 || requests != 0 {
		t.Fatal("published or asked with nothing to report")
	}
	evidence.CircuitOpen = true
	s.step(t.Context())
	if len(published) != 1 || published[0].State != StateChecking || requests != 1 || s.Current() != published[0] {
		t.Fatalf("published %v, requests %d", published, requests)
	}
	s.step(t.Context())
	if len(published) != 1 {
		t.Fatal("an unchanged verdict was published again")
	}
}

func TestServiceNeedsItsDependencies(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("accepted missing dependencies")
	}
}
