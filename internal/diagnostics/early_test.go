package diagnostics

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/netip"
	"testing"
	"time"
)

func TestEarlyRoundsCoalesceAndKeepAFiveMinuteFloor(t *testing.T) {
	s, now, _ := service(t, func(context.Context, Target) string { return "reachable" })
	if !s.RequestEarly(*now) {
		t.Fatal("first early round refused")
	}
	if !s.RequestEarly(*now) || len(s.wake) != 1 {
		t.Fatal("early request did not coalesce with the running round")
	}
	<-s.wake
	s.check(t.Context())
	*now = now.Add(4 * time.Minute)
	if s.RequestEarly(*now) {
		t.Fatal("early round ran inside the five-minute floor")
	}
	*now = now.Add(time.Minute)
	if !s.RequestEarly(*now) {
		t.Fatal("early round refused after the floor")
	}
	<-s.wake
	s.check(t.Context())
	cfg := s.Current().Config
	cfg.Enabled = false
	if err := s.Configure(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Hour)
	if s.RequestEarly(*now) {
		t.Fatal("early round ran with automatic checks off")
	}
}

func TestAwaySettingKeepsResultsAndOldConfigsReadAsHome(t *testing.T) {
	s, now, repo := service(t, func(context.Context, Target) string { return "reachable" })
	if s.Current().Config.Away != AwayHome {
		t.Fatal("default is not home")
	}
	round(t, s, now)
	if err := s.SetAway(t.Context(), AwayVPN); err != nil {
		t.Fatal(err)
	}
	if s.Current().Config.Away != AwayVPN || len(s.Current().Results) == 0 {
		t.Fatal("away change lost results or did not apply")
	}
	var saved Config
	if err := json.Unmarshal(repo.raw, &saved); err != nil || saved.Away != AwayVPN {
		t.Fatal("away not persisted")
	}
	if s.SetAway(t.Context(), "tunnel") == nil {
		t.Fatal("unknown away wording accepted")
	}
	// A configuration saved before the away setting was added has no away field.
	repo.raw = json.RawMessage(`{"enabled":true,"interval_minutes":15,"resolvers":["1.1.1.1"],"notices":false,"quiet_start":0,"quiet_end":0}`)
	old, err := New(t.Context(), Options{Repository: repo, Now: func() time.Time { return *now }, Jitter: func(time.Duration) time.Duration { return 0 },
		Logger: slog.New(slog.DiscardHandler), Probe: func(context.Context, Target) string { return "reachable" }})
	if err != nil || old.Current().Config.Away != AwayHome {
		t.Fatalf("old configuration: %v", err)
	}
	cfg := DefaultConfig()
	cfg.Away = "elsewhere"
	if cfg.Validate() == nil {
		t.Fatal("invalid away validated")
	}
}

func TestAddressRowAndChangeTracking(t *testing.T) {
	s, now, _ := service(t, func(context.Context, Target) string { return "reachable" })
	status, address := "reachable", netip.MustParseAddr("8.8.4.4")
	s.opts.Address = func(context.Context) (string, netip.Addr) { return status, address }
	s.opts.AddressHost = AddressHost
	round(t, s, now)
	report := s.Current()
	last := report.Results[len(report.Results)-1]
	if last.Kind != "web" || last.Host != AddressHost || last.LastSuccessAt == 0 || report.Address != "8.8.4.4" || report.AddressChangedAt != 0 {
		t.Fatalf("first address round: %+v %+v", last, report)
	}
	status, address = "http_failed", netip.Addr{}
	round(t, s, now)
	if s.Current().Address != "8.8.4.4" {
		t.Fatal("a failed check forgot the last address")
	}
	status, address = "reachable", netip.MustParseAddr("9.9.9.9")
	round(t, s, now)
	if s.Current().Address != "9.9.9.9" || s.Current().AddressChangedAt != now.UnixMilli() {
		t.Fatal("address change not recorded")
	}
}

func TestAddressFailureAloneRaisesNoNotice(t *testing.T) {
	failed, resolverFailed, unknown := classify([]Result{{Kind: "broker", Status: "reachable"}, {Kind: "web", Status: "http_failed"}})
	if failed || resolverFailed || unknown {
		t.Fatal("address check raised a notice")
	}
}

func TestFirstRoundRunsAMinuteAfterStart(t *testing.T) {
	s, now, _ := service(t, func(context.Context, Target) string { return "reachable" })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for s.Current().NextCheckAt == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	got := s.Current().NextCheckAt
	cancel()
	<-done
	if got != now.Add(FirstCheckAfter).UnixMilli() {
		t.Fatalf("first round at %d, want %d", got, now.Add(FirstCheckAfter).UnixMilli())
	}
}
