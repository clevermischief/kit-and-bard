package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/apikey"
	"kitandbard/internal/commandlog"
)

// A dashboard command reaches the command path marked as Kit & Bard's own pages, with the
// route it came through and no client address.
func TestDashboardCommandsCarryTheWebSource(t *testing.T) {
	var mu sync.Mutex
	var got commandlog.CommandSource
	f, _ := commandFixture(t, "none", commandFunc(func(ctx context.Context, _ string, _ actor.ControlRequest) error {
		mu.Lock()
		defer mu.Unlock()
		got = commandlog.SourceFrom(ctx)
		return nil
	}))
	if w := f.request(t, "POST", "/api/v1/players/invented/commands", controlBody("pause")); w.Code != 202 {
		t.Fatal(w.Code, w.Body)
	}
	mu.Lock()
	defer mu.Unlock()
	if got.Kind != commandlog.KindWeb || got.Via != "player_controls" || got.Name != "" || got.ClientIP != "" {
		t.Fatalf("source %+v", got)
	}
}

func TestCommandLogRouteFiltersAndPages(t *testing.T) {
	f, _, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	path := "/api/herald/v1/players/invented/commands"
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"pause"}`, keySecret, ""}); w.Code != 202 {
		t.Fatal(w.Code, w.Body)
	}
	w := f.request(t, "GET", "/api/v1/commands?kind=jukebox&source=7", "")
	var page CommandLogPage
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page.Entries) != 1 {
		t.Fatal(w.Code, w.Body)
	}
	entry := page.Entries[0]
	if entry.Source.Kind != commandlog.KindJukebox || entry.Source.Name != "Kitchen" || entry.PlayerName != "Purple" || entry.Result != "sent" {
		t.Fatalf("entry %+v", entry)
	}
	if entry.Source.ClientIP != "192.0.2.1" { // httptest's client address: keys record theirs
		t.Fatal("a key's command lost its client address", entry.Source.ClientIP)
	}
	if w := f.request(t, "GET", "/api/v1/commands?before=-1", ""); w.Code != 400 {
		t.Fatal("bad filter accepted", w.Code)
	}
}

// Only a jukebox key opens the jukebox page and its routes; an expired key opens nothing.
func TestOtherKeysAndExpiredKeysStayOffTheJukebox(t *testing.T) {
	f, store, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	store.mu.Lock()
	store.j.Permissions = []string{apikey.PermPlayersRead, apikey.PermCardsRead}
	store.mu.Unlock()
	if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""}); w.Code != http.StatusForbidden {
		t.Fatal("a key without the jukebox page read the jukebox state", w.Code)
	}
	if w := f.request(t, "GET", "/jukebox/"+keySecret, ""); w.Code != http.StatusNotFound {
		t.Fatal("a key without the jukebox page opened it", w.Code)
	}
	expired := &expiringKeys{fakeKeys: store}
	f2, _, _ := keyFixtureWith(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) { o.Keys = expired })
	if w := heraldRequest(t, f2, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""}); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "key_expired") {
		t.Fatal("an expired key was admitted", w.Code, w.Body)
	}
}

type expiringKeys struct{ *fakeKeys }

func (e *expiringKeys) Authenticate(context.Context, string, string) (apikey.Key, error) {
	return apikey.Key{}, apikey.ErrExpired
}

// Behind a trusted proxy the client is the last address the proxy added; a client cannot
// name itself by adding its own entry, and an untrusted peer is taken as it is.
func TestClientAddressTrustsOnlyConfiguredProxies(t *testing.T) {
	g, err := newGuard(SecurityOptions{PublicURL: "http://example.com", TrustedProxies: []string{"10.0.0.1", "10.9.0.0/16"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		peer, forwarded, want string
	}{
		{"10.0.0.1:4000", "192.168.1.20", "192.168.1.20"},
		{"10.0.0.1:4000", "6.6.6.6, 192.168.1.20", "192.168.1.20"},
		{"10.0.0.1:4000", "192.168.1.20, 10.9.3.4", "192.168.1.20"},
		{"192.168.1.30:4000", "192.168.1.20", "192.168.1.30"},
		{"10.0.0.1:4000", "", "10.0.0.1"},
		{"10.0.0.1:4000", "not-an-address", "10.0.0.1"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com/", nil)
		r.RemoteAddr = tc.peer
		if tc.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		if got := g.clientAddress(r); got != tc.want {
			t.Errorf("%s via %q: %s, want %s", tc.peer, tc.forwarded, got, tc.want)
		}
	}
	if _, err := newGuard(SecurityOptions{PublicURL: "http://example.com", TrustedProxies: []string{"proxy.lan"}}); err == nil {
		t.Fatal("a name was accepted as a trusted proxy")
	}
}
