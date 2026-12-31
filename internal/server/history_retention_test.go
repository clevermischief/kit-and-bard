package server

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/modules"
)

func retentionFixture(t *testing.T, mode string) *accountFixture {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	service, err := history.New(t.Context(), f.store, "retention", slog.New(slog.DiscardHandler), history.Options{Now: time.Now, RetentionStore: f.store})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), HistorySettings: service}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRetentionAPIConfirmationStalenessAndValidation(t *testing.T) {
	f := retentionFixture(t, "none")
	w := f.request(t, "GET", "/api/v1/history/retention", "")
	var policy history.RetentionPolicy
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &policy) != nil || policy.Days != 365 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Body)
	}
	change := history.RetentionChange{Days: 30, Expected: policy}
	put := func(change history.RetentionChange) int {
		t.Helper()
		raw, err := json.Marshal(change)
		if err != nil {
			t.Fatal(err)
		}
		return f.request(t, "PUT", "/api/v1/history/retention", string(raw)).Code
	}
	if code := put(change); code != 409 {
		t.Fatal("missing confirmation", code)
	}
	change.ConfirmShortening = true
	if code := put(change); code != 200 {
		t.Fatal(code)
	}
	if code := put(change); code != 409 {
		t.Fatal("stale save", code)
	}
	change.Days = 3651
	if code := put(change); code != 400 {
		t.Fatal("invalid days", code)
	}
	for _, raw := range []string{`{"days":1.5}`, `{"days":"30"}`, `{"days":30,"unknown":true}`} {
		if w := f.request(t, "PUT", "/api/v1/history/retention", raw); w.Code != 400 {
			t.Fatal(raw, w.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("local policy contacted provider")
	}
}

func TestRetentionAPIKeepsAuthenticationAndRequestGuards(t *testing.T) {
	f := retentionFixture(t, "admin")
	for _, method := range []string{"GET", "PUT"} {
		body := ""
		if method == "PUT" {
			body = "{}"
		}
		if w := f.request(t, method, "/api/v1/history/retention", body); w.Code != 401 {
			t.Fatal(method, w.Code)
		}
	}
	f = retentionFixture(t, "none")
	for _, method := range []string{"GET", "PUT"} {
		r := httptest.NewRequestWithContext(t.Context(), method, "http://malicious.test/api/v1/history/retention", strings.NewReader("{}"))
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != 421 {
			t.Fatal("host guard", method, w.Code)
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), "PUT", "http://example.com/api/v1/history/retention", strings.NewReader("{}"))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://malicious.test")
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("origin guard", w.Code)
	}
}
