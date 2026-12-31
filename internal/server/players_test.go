package server

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/storage/tenantdb"
	"kitandbard/internal/yoto"
)

func TestPlayerDiscoveryStatesNeverContactPlatformOrInventFleet(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	check := func(want string) {
		t.Helper()
		w := f.request(t, "GET", "/api/v1/players", "")
		var report PlayerList
		if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || report.Status != want || report.Players == nil || len(report.Players) != 0 {
			t.Fatalf("unexpected fleet: %d %+v", w.Code, report)
		}
		if f.calls.Load() != 0 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("discovery contacted upstream or allowed caching")
		}
	}
	check("not_linked")
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "private-access", RefreshToken: "private-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
	check("unavailable")
	if err := f.store.RequireSignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	check("needs_sign_in")
}

func TestPlayerRouteRequiresAdminAndHonorsHostBoundary(t *testing.T) {
	f := testAccounts(t, "admin", "http://example.com")
	if w := f.request(t, "GET", "/api/v1/players", ""); w.Code != 401 || strings.Contains(w.Body.String(), "players\"") {
		t.Fatal("private player route bypassed administrator login")
	}
	f = testAccounts(t, "none", "http://example.com")
	r := httptest.NewRequestWithContext(t.Context(), "GET", "http://attacker.test/api/v1/players", nil)
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if w.Code != 421 {
		t.Fatal("player route bypassed host boundary")
	}
}

func TestPlayerRouteDoesNotRepairOrDiscloseCorruptCredentials(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	if err := f.store.SaveAccount(t.Context(), tenantdb.SaveAccountParams{RefreshCipher: []byte("private-corrupt-credential")}); err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api/v1/players", "")
	wantBody := `{"error":"players_unavailable","request_id":"` + w.Header().Get("X-Request-ID") + `"}`
	if w.Code != 503 || len(w.Header().Get("X-Request-ID")) != 16 || strings.TrimSpace(w.Body.String()) != wantBody || f.calls.Load() != 0 {
		t.Fatalf("unexpected credential failure: %d %s", w.Code, w.Body)
	}
	state, err := f.store.Account(t.Context())
	if err != nil || state.Status != "ok" {
		t.Fatal("player report modified account state")
	}
}
