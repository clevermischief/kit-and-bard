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
	"kitandbard/internal/modules"
)

func diagnosticFixture(t *testing.T, mode string) *accountFixture {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	s, err := diagnostics.New(t.Context(), diagnostics.Options{Repository: f.store, Now: time.Now, Jitter: func(time.Duration) time.Duration { return 0 },
		Logger: slog.New(slog.DiscardHandler), Probe: func(context.Context, diagnostics.Target) string {
			t.Error("HTTP launched network work")
			return "reachable"
		}})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Diagnostics: s}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestDiagnosticsRoutesAreReadOnlyUntilExplicitQueuedCheck(t *testing.T) {
	f := diagnosticFixture(t, "none")
	w := f.request(t, "GET", "/api/v1/system/diagnostics", "")
	var report diagnostics.Report
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || report.Config.IntervalMinutes != 15 || report.Running {
		t.Fatal("invalid initial report")
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable diagnostics")
	}
	for _, body := range []string{`{"interval_minutes":4,"resolvers":["8.8.8.8"]}`, `{"interval_minutes":15,"resolvers":["169.254.169.254"]}`, `{"interval_minutes":15,"resolvers":["https://example.com?token=secret"]}`} {
		if w := f.request(t, "PUT", "/api/v1/system/diagnostics/config", body); w.Code != 400 || strings.Contains(w.Body.String(), "secret") {
			t.Fatal("unsafe setting accepted/leaked")
		}
	}
	body := `{"enabled":false,"interval_minutes":30,"resolvers":["8.8.8.8"],"notices":true,"quiet_start":22,"quiet_end":7}`
	if w := f.request(t, "PUT", "/api/v1/system/diagnostics/config", body); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := f.request(t, "POST", "/api/v1/system/diagnostics/check", `{}`); w.Code != 202 {
		t.Fatal("manual check not queued")
	}
	if w := f.request(t, "POST", "/api/v1/system/diagnostics/check", `{}`); w.Code != 202 {
		t.Fatal("concurrent check not coalesced")
	}
	if f.calls.Load() != 0 {
		t.Fatal("diagnostics contacted credentials endpoint")
	}
}

func TestDiagnosticsRetainsAuthenticationOriginAndHostGuards(t *testing.T) {
	f := diagnosticFixture(t, "admin")
	for _, route := range []struct{ method, path, body string }{{"GET", "/api/v1/system/diagnostics", ""}, {"POST", "/api/v1/system/diagnostics/check", `{}`}, {"PUT", "/api/v1/system/diagnostics/config", `{}`}} {
		if w := f.request(t, route.method, route.path, route.body); w.Code != 401 {
			t.Fatal("admin guard bypassed")
		}
	}
	f = diagnosticFixture(t, "none")
	for _, tc := range []struct {
		origin, content, host, site string
		status                      int
	}{
		{"http://attacker.test", "application/json", "example.com", "same-origin", 403},
		{"http://example.com", "text/plain", "example.com", "same-origin", 415},
		{"http://example.com", "application/json", "attacker.test", "same-origin", 421},
		{"http://example.com", "application/json", "example.com", "cross-site", 403},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com/api/v1/system/diagnostics/check", strings.NewReader(`{}`))
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.content)
		r.Header.Set("Sec-Fetch-Site", tc.site)
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("guard status %d wanted %d", w.Code, tc.status)
		}
	}
}
