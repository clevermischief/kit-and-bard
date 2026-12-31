package server

import (
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/modules"
)

func TestHistoryRouteRequiresAdminAndValidFilters(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), History: f.store.PlayerReports(f.store.LibraryReportMetadata())}})
	if err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api/v1/history", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"entries":[]`) {
		t.Fatal(w.Code, w.Body)
	}
	for _, query := range []string{"from=no", "from=2026-10-28T00:00:00Z&to=2026-10-27T00:00:00Z", "cursor=broken", "cursor=-1:entry", "search=" + strings.Repeat("a", 513), "search=%FF"} {
		w := f.request(t, "GET", "/api/v1/history?"+query, "")
		if w.Code != 400 {
			t.Fatal(query, w.Code, w.Body)
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), "GET", "http://malicious.test/api/v1/history", nil)
	w = httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if w.Code != 421 {
		t.Fatal("Host protection missing", w.Code)
	}
	admin := testAccounts(t, "admin", "http://example.com")
	if w := admin.request(t, "GET", "/api/v1/history", ""); w.Code != 401 {
		t.Fatal("unauthenticated history exposed", w.Code)
	}
}
