package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"
)

type memorySettings struct {
	mu   sync.Mutex
	raw  json.RawMessage
	fail bool
}

func (m *memorySettings) Setting(ctx context.Context, _ string) (json.RawMessage, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append(json.RawMessage(nil), m.raw...), m.raw != nil, ctx.Err()
}
func (m *memorySettings) PutSetting(ctx context.Context, _ string, raw json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("private storage failure")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.raw = append(json.RawMessage(nil), raw...)
	return nil
}

func service(t *testing.T, probe func(context.Context, Target) string) (*Service, *time.Time, *memorySettings) {
	t.Helper()
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	repo := &memorySettings{}
	s, err := New(t.Context(), Options{Repository: repo, Now: func() time.Time { return now }, Jitter: func(time.Duration) time.Duration { return 0 },
		Logger: slog.New(slog.DiscardHandler), Probe: probe, Targets: []Target{{Kind: "broker", Host: "broker.example"}}})
	if err != nil {
		t.Fatal(err)
	}
	return s, &now, repo
}

func round(t *testing.T, s *Service, now *time.Time) {
	t.Helper()
	*now = now.Add(time.Minute)
	if !s.Request(*now) {
		t.Fatal("request rejected")
	}
	<-s.wake
	s.check(t.Context())
}

func TestCoalescingCooldownAndLastSuccess(t *testing.T) {
	status, calls := "reachable", 0
	s, now, _ := service(t, func(context.Context, Target) string { calls++; return status })
	firstRequest, secondRequest := s.Request(*now), s.Request(*now)
	if !firstRequest || !secondRequest || len(s.wake) != 1 {
		t.Fatal("work did not coalesce")
	}
	<-s.wake
	s.check(t.Context())
	if calls != 4 || s.Request(*now) {
		t.Fatal("cooldown bypassed")
	}
	first := s.Current()
	if first.Running || first.NextCheckAt != now.Add(15*time.Minute).UnixMilli() {
		t.Fatal("bad schedule")
	}
	status = "tcp_failed"
	round(t, s, now)
	second := s.Current()
	if second.Results[0].LastSuccessAt != first.Results[0].CheckedAt || second.Results[0].CheckedAt <= first.Results[0].CheckedAt {
		t.Fatal("lost last success")
	}
	second.Results[0].Host = "mutated"
	second.Config.Resolvers[0] = "mutated"
	if s.Current().Results[0].Host != "broker.example" || s.Current().Config.Resolvers[0] != "1.1.1.1" {
		t.Fatal("mutable report escaped")
	}
}

func TestConfigurationPersistsWithoutResultsAndNeverRunsOnRead(t *testing.T) {
	s, now, repo := service(t, func(context.Context, Target) string { t.Fatal("read/config launched a probe"); return "" })
	cfg := DefaultConfig()
	cfg.Enabled = false
	cfg.IntervalMinutes = 30
	cfg.Resolvers = append(cfg.Resolvers, "208.67.222.222")
	if err := s.Configure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	if s.Current().NextCheckAt != 0 {
		t.Fatal("disabled scheduled work")
	}
	restarted, err := New(t.Context(), s.opts)
	if err != nil || !reflect.DeepEqual(restarted.Current().Config, cfg) || len(restarted.Current().Results) != 0 {
		t.Fatal("configuration not restored")
	}
	repo.fail = true
	cfg.IntervalMinutes = 60
	if s.Configure(t.Context(), cfg) == nil || s.Current().Config.IntervalMinutes != 30 {
		t.Fatal("failed write changed live config")
	}
	repo.fail = false
	s.Request(*now)
	if s.Configure(t.Context(), cfg) == nil {
		t.Fatal("changed targets during running check")
	}
}

func TestWorkerCancellationIsJoinedAndDoesNotPublishFailures(t *testing.T) {
	entered := make(chan struct{})
	s, now, _ := service(t, func(ctx context.Context, _ Target) string { close(entered); <-ctx.Done(); return "tcp_failed" })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	s.Request(*now)
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("probe did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker leaked")
	}
	if s.Current().Running || len(s.Current().Results) != 0 {
		t.Fatal("shutdown published a failure")
	}
}

func TestAutomaticDeadlineIncludesJitterAndNeverOverlaps(t *testing.T) {
	s, now, _ := service(t, func(ctx context.Context, _ Target) string {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 5*time.Second {
			t.Error("probe lacks bounded deadline")
		}
		return "reachable"
	})
	s.opts.Jitter = func(time.Duration) time.Duration { return 30 * time.Second }
	cfg := DefaultConfig()
	cfg.IntervalMinutes = 5
	if err := s.Configure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	deadline := now.Add(5*time.Minute + 30*time.Second)
	if s.Current().NextCheckAt != deadline.UnixMilli() {
		t.Fatal("schedule ignores interval/jitter")
	}
	s.tick(deadline.Add(-time.Millisecond))
	if len(s.wake) != 0 {
		t.Fatal("automatic check ran early")
	}
	s.tick(deadline)
	s.tick(deadline)
	if len(s.wake) != 1 {
		t.Fatal("overlapping automatic checks")
	}
	<-s.wake
	s.check(t.Context())
}

func TestNoticesHysteresisQuietHoursAndResolverScope(t *testing.T) {
	status := "resolver_failed"
	s, now, _ := service(t, func(_ context.Context, target Target) string {
		if target.Kind == "resolver" {
			return status
		}
		return "reachable"
	})
	cfg := DefaultConfig()
	cfg.Notices = true
	cfg.QuietStart = 11
	cfg.QuietEnd = 13
	if err := s.Configure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	round(t, s, now)
	round(t, s, now)
	if s.Current().Notice != "" {
		t.Fatal("quiet hours ignored")
	}
	status = "reachable"
	round(t, s, now)
	round(t, s, now)
	*now = now.Add(2 * time.Hour)
	round(t, s, now)
	if s.Current().Notice != "recovered" {
		t.Fatal("quiet-hours recovery lost or stale outage released")
	}
	status = "resolver_failed"
	round(t, s, now)
	if s.Current().Notice != "recovered" {
		t.Fatal("one failure alerted")
	}
	round(t, s, now)
	if s.Current().Notice != "resolver_unreachable" {
		t.Fatal("resolver failure became general outage")
	}
	stamp := s.Current().NoticeAt
	round(t, s, now)
	if s.Current().NoticeAt != stamp {
		t.Fatal("duplicate notice")
	}
	status = "deferred"
	round(t, s, now)
	if s.Current().NoticeAt != stamp {
		t.Fatal("deferred became outage/recovery")
	}
}
