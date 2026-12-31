package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestBoundaryRejectsRebindingAndCrossOriginWrites(t *testing.T) {
	g, err := newGuard(SecurityOptions{PublicURL: "https://dashboard.test", PublicHosts: []string{"192.168.1.2"}})
	if err != nil {
		t.Fatal(err)
	}
	h := g.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var body struct {
				Value string `json:"value"`
			}
			if !readJSON(w, r, &body) {
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		name, method, host, origin, site, content string
		code                                      int
	}{
		{"page read", "GET", "dashboard.test", "", "same-origin", "", 204},
		{"opened address", "GET", "dashboard.test", "", "none", "", 204},
		{"script read", "GET", "dashboard.test", "", "", "", 403},
		{"cross-site read", "GET", "dashboard.test", "", "cross-site", "", 403},
		{"sibling read", "GET", "dashboard.test", "", "same-site", "", 403},
		{"rebind read", "GET", "attacker.test", "", "same-origin", "", 421},
		{"metadata host", "GET", "169.254.169.254", "", "", "", 421},
		{"same origin", "POST", "dashboard.test", "https://dashboard.test", "same-origin", "application/json", 204},
		{"sibling site", "POST", "dashboard.test", "https://other.test", "same-site", "application/json", 403},
		{"null origin", "POST", "dashboard.test", "null", "same-origin", "application/json", 403},
		{"missing origin", "POST", "dashboard.test", "", "same-origin", "application/json", 403},
		{"script write", "POST", "dashboard.test", "", "", "application/json", 403},
		{"opened write", "POST", "dashboard.test", "https://dashboard.test", "none", "application/json", 403},
		{"wrong scheme", "POST", "dashboard.test", "ftp://dashboard.test", "same-origin", "application/json", 403},
		{"form", "POST", "dashboard.test", "https://dashboard.test", "same-origin", "text/plain", 415},
		{"LAN origin", "POST", "192.168.1.2:8080", "http://192.168.1.2:8080", "same-origin", "application/json; charset=utf-8", 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), tc.method, "http://"+tc.host+"/api/v1/example", strings.NewReader(`{"value":"x"}`))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header.Set("Content-Type", tc.content)
			r.Header.Set("X-Forwarded-Host", "dashboard.test")
			r.Header.Set("X-Forwarded-Proto", "https")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatalf("status %d, want %d", w.Code, tc.code)
			}
		})
	}
}

func TestProxiedAliasOriginsNeedTheirOwnHost(t *testing.T) {
	g, err := newGuard(SecurityOptions{PublicURL: "https://dashboard.test", PublicAliases: []string{"https://second.test"}})
	if err != nil {
		t.Fatal(err)
	}
	h := g.protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, tc := range []struct {
		host, origin string
		code         int
	}{
		{"second.test", "https://second.test", 204},
		{"Second.Test", "https://second.test", 204},
		{"dashboard.test", "https://dashboard.test", 204},
		{"second.test", "https://dashboard.test", 403}, // origin of the other name
		{"dashboard.test", "https://second.test", 403},
		{"second.test", "https://third.test", 403},
		{"third.test", "https://third.test", 421},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://"+tc.host+"/api/v1/example", strings.NewReader(`{}`))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatalf("%s from %s: status %d, want %d", tc.host, tc.origin, w.Code, tc.code)
		}
	}
	for _, bad := range []string{"second.test", "https://second.test/path", "ftp://second.test", "https://user@second.test"} {
		if _, err := newGuard(SecurityOptions{PublicURL: "https://dashboard.test", PublicAliases: []string{bad}}); err == nil {
			t.Fatalf("accepted alias %q", bad)
		}
	}
}

func TestJSONLimitsFromKitAndBardPages(t *testing.T) {
	g, err := newGuard(SecurityOptions{PublicURL: "http://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	h := g.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Value string `json:"value"`
		}
		if readJSON(w, r, &body) {
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{"value":"ok"}`, 204}, {`{"value":"ok"} {}`, 400}, {`{"unexpected":"x"}`, 400},
		{`{"value":"` + strings.Repeat("x", 70<<10) + `"}`, 413},
		{`{"value":"ok"}` + strings.Repeat(" ", 70<<10), 413},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com/api/v1/test", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://example.com")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("status %d, want %d", w.Code, tc.code)
		}
	}
}

// The old opt-in header no longer admits a script to the dashboard API, and the
// refusal names the way in.
func TestDashboardAPIRefusesScriptsWithTheOldHeader(t *testing.T) {
	g, err := newGuard(SecurityOptions{PublicURL: "http://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	h := g.protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, method := range []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"} {
		r := httptest.NewRequestWithContext(t.Context(), method, "http://example.com/api/v1/players", strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-KitAndBard-CSRF", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "api_key_required") {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body)
		}
	}
	for _, path := range []string{"/healthz", "/readyz", "/"} {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com"+path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNoContent {
			t.Fatalf("%s refused: %d", path, w.Code)
		}
	}
}

func TestPlainLANHTTPBrowsersAdmittedWithOriginAndHostGuards(t *testing.T) {
	g, err := newGuard(SecurityOptions{
		PublicURL:     "http://192.168.1.50:8080",
		PublicAliases: []string{"http://kitandbard.lan:8080"},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := g.protect(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, tc := range []struct {
		name, method, host, origin, site, content string
		code                                      int
	}{
		{"LAN IP read without fetch metadata", "GET", "192.168.1.50:8080", "", "", "", 204},
		{"LAN alias read without fetch metadata", "GET", "kitandbard.lan:8080", "", "", "", 204},
		{"LAN IP write with matching origin", "POST", "192.168.1.50:8080", "http://192.168.1.50:8080", "", "application/json", 204},
		{"LAN alias write with matching origin", "POST", "kitandbard.lan:8080", "http://kitandbard.lan:8080", "", "application/json", 204},
		{"LAN write without origin rejected", "POST", "192.168.1.50:8080", "", "", "application/json", 403},
		{"LAN write cross origin rejected", "POST", "192.168.1.50:8080", "http://evil.lan", "", "application/json", 403},
		{"LAN write cross-site header rejected", "POST", "192.168.1.50:8080", "http://192.168.1.50:8080", "cross-site", "application/json", 403},
		{"LAN read cross-site header rejected", "GET", "192.168.1.50:8080", "", "cross-site", "", 403},
		{"LAN write form body rejected", "POST", "192.168.1.50:8080", "http://192.168.1.50:8080", "", "text/plain", 415},
		{"loopback read still needs fetch metadata", "GET", "localhost:8080", "", "", "", 403},
		{"untrusted host rejected", "GET", "attacker.lan:8080", "", "", "", 421},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), tc.method, "http://"+tc.host+"/api/v1/setup/status", strings.NewReader(`{}`))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header.Set("Content-Type", tc.content)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatalf("status %d, want %d (body: %s)", w.Code, tc.code, w.Body.String())
			}
		})
	}
}
