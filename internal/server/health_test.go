package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/diagnostics"
	"kitandbard/internal/health"
	"kitandbard/internal/modules"
)

type fixedHealth health.Verdict

func (f fixedHealth) Current() health.Verdict { return health.Verdict(f) }

func TestHealthRouteDefaultsWithoutAMonitor(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	w := f.request(t, "GET", "/api/v1/system/health", "")
	var report HealthReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil {
		t.Fatalf("health route: %d", w.Code)
	}
	if report.Verdict.State != health.StateOK || report.Away != diagnostics.AwayHome || len(report.Resolvers) != 3 {
		t.Fatalf("defaults: %+v", report)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable health report")
	}
}

func TestHealthRouteReportsVerdictAndAwaySetting(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	diag, err := diagnostics.New(t.Context(), diagnostics.Options{Repository: f.store, Now: time.Now, Jitter: func(time.Duration) time.Duration { return 0 },
		Logger: slog.New(slog.DiscardHandler), Probe: func(context.Context, diagnostics.Target) string {
			t.Error("HTTP launched network work")
			return "reachable"
		}})
	if err != nil {
		t.Fatal(err)
	}
	verdict := fixedHealth{State: health.StateProblem, Cause: health.CauseYoto, Since: 42}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now,
			Random: strings.NewReader("unused"), Diagnostics: diag, Health: verdict}})
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"away":"tunnel"}`, `{"away":""}`, `{"away":"vpn","extra":1}`} {
		if w := f.request(t, "PUT", "/api/v1/system/diagnostics/away", body); w.Code != 400 {
			t.Fatalf("%s accepted: %d", body, w.Code)
		}
	}
	if w := f.request(t, "PUT", "/api/v1/system/diagnostics/away", `{"away":"vpn"}`); w.Code != 200 {
		t.Fatalf("away not saved: %d", w.Code)
	}
	var report HealthReport
	w := f.request(t, "GET", "/api/v1/system/health", "")
	if json.Unmarshal(w.Body.Bytes(), &report) != nil || report.Verdict != health.Verdict(verdict) || report.Away != diagnostics.AwayVPN {
		t.Fatalf("report: %s", w.Body.String())
	}
	if f.calls.Load() != 0 {
		t.Fatal("health contacted account endpoints")
	}
}

func TestHealthEventsReachUnlinkedTabsWithoutAnID(t *testing.T) {
	b := testEvents(t)
	f := testAccounts(t, "none", "http://example.com", b)
	b.Publish(PlayerList{Status: "not_linked", Players: []PlayerView{}})
	srv := httptest.NewServer(f.srv.Handler)
	defer func() { b.Close(); srv.Close() }()
	response, scanner := openEvents(t, srv, "")
	defer func() { _ = response.Body.Close() }()
	if first := readEvent(t, scanner); first.kind != "snapshot" {
		t.Fatal("missing initial snapshot")
	}
	b.PublishHealth(HealthReport{Verdict: health.Verdict{State: health.StateProblem, Cause: health.CauseSignIn, Grant: "players"},
		Resolvers: []string{"1.1.1.1"}, Away: diagnostics.AwayHome})
	event := readEvent(t, scanner)
	if event.kind != "health" || event.id != "" || !strings.Contains(event.data, `"cause":"sign_in"`) {
		t.Fatalf("health event: %+v", event)
	}
}
