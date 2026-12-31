package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kitandbard/internal/apikey"
)

// An open stream and a fresh GET must agree after the next key check.
func TestHeraldRechecksStreamAccess(t *testing.T) {
	for _, change := range []string{"remove player access", "change dashboard address"} {
		t.Run(change, func(t *testing.T) {
			a := &accountHandlers{keyLimits: newKeyLimiter()}
			f, store, _ := keyFixtureWith(t, "none", nil, func(opts *AccountOptions) { a.opts = *opts })
			const path = "/api/herald/v1/events"
			const origin = "https://tablet.test"
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com"+path, nil)
			req.Header.Set("Authorization", "Bearer "+keySecret)
			req.Header.Set("Origin", origin)
			w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
			stream := heraldStream{a: a, r: req, w: w, controller: http.NewResponseController(w), j: store.j}
			if !stream.recheck() || !strings.Contains(w.Body.String(), "event: players") {
				t.Fatal("no initial player snapshot")
			}
			withdrawStreamAccess(store, change)
			if got := heraldRequest(t, f, heraldCall{"GET", path, "", keySecret, origin}); got.Code != http.StatusForbidden {
				t.Errorf("fresh request returned %d, want 403", got.Code)
			}
			w.Body.Reset()
			if stream.recheck() || !strings.Contains(w.Body.String(), "event: revoked") || strings.Contains(w.Body.String(), "event: players") {
				t.Error("stream must end with revocation and no further snapshot")
			}
		})
	}
}

func withdrawStreamAccess(store *fakeKeys, change string) {
	store.j.Revision++
	if change == "remove player access" {
		store.j.Permissions = []string{apikey.PermCardsRead}
	} else {
		store.j.Origins = []string{"https://other.test"}
	}
}

// Behind an HTTPS reverse proxy (r.TLS == nil), the server's own configured HTTPS origin
// must remain allowed for its built-in jukebox page even when key.Origins restricts external origins.
func TestHeraldAllowsConfiguredProxiedHTTPSOrigin(t *testing.T) {
	g, err := newGuard(SecurityOptions{
		PublicURL:     "https://kb.home.test",
		PublicAliases: []string{"https://alias.home.test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := &accountHandlers{sameOrigin: g.sameOrigin}
	key := apikey.Key{Origins: []string{"https://ha.home.test"}}
	for _, tc := range []struct {
		name, host, origin string
		want               bool
	}{
		{"configured public HTTPS origin", "kb.home.test", "https://kb.home.test", true},
		{"configured alias HTTPS origin", "alias.home.test", "https://alias.home.test", true},
		{"listed external dashboard origin", "kb.home.test", "https://ha.home.test", true},
		{"mismatched alias origin for host", "kb.home.test", "https://alias.home.test", false},
		{"unlisted third-party origin", "kb.home.test", "https://evil.test", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+tc.host+"/api/herald/v1/players/p1/commands", nil)
			r.Header.Set("Origin", tc.origin)
			if got := a.originAllowed(r, key); got != tc.want {
				t.Fatalf("originAllowed(%s, %s) = %v, want %v", tc.host, tc.origin, got, tc.want)
			}
		})
	}
}
