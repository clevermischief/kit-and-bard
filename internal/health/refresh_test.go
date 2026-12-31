package health

import (
	"testing"
	"time"

	"kitandbard/internal/diagnostics"
)

func TestRefreshDelay(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failures map[string]string
		pause    bool
	}{
		{"internet down", failing("tcp_failed", "broker", "api", "authentication", "artwork", "icons", "resolver", "web"), true},
		{"authentication unreachable", map[string]string{"authentication": "dns_failed", "icons": "deferred"}, true},
		{"provider outage", failing("tls_failed", "api"), true},
		{"broker only", failing("tcp_failed", "broker"), false},
		{"resolver only", failing("resolver_failed", "resolver"), false},
		{"no evidence", failing("deferred", "authentication"), false},
		{"healthy", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Round{Enabled: true, CheckedAt: start.UnixMilli(), Results: rows(tc.failures)}
			var want time.Duration
			if tc.pause {
				want = diagnostics.EarlyEvery - time.Second
			}
			if got := r.RefreshDelay(start.Add(time.Second)); got != want {
				t.Fatalf("delay %v want %v", got, want)
			}
			if r.RefreshDelay(start.Add(diagnostics.EarlyEvery)) != 0 || r.RefreshDelay(start.Add(-time.Hour)) != 0 {
				t.Fatal("stale evidence deferred refresh")
			}
			r.Enabled = false
			if r.RefreshDelay(start) != 0 {
				t.Fatal("disabled checks deferred refresh")
			}
		})
	}
}
