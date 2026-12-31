package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"kitandbard/internal/modules"
	"kitandbard/internal/storage/tenantdb"
)

func TestUnlinkedNoLoginInstanceIsReadyWithoutUpstreamRequests(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	w := f.request(t, "GET", "/readyz", "")
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"ready":true}` {
		t.Fatalf("readiness: %d %s", w.Code, w.Body)
	}
	w = f.request(t, "GET", "/api/v1/system/status", "")
	var status SystemStatus
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || !status.Ready || status.Authentication != "none" || status.Account != "not_linked" || status.Storage != "ok" || status.Web != "ok" {
		t.Fatalf("wrong instance report: %+v", status)
	}
	if f.calls.Load() != 0 {
		t.Fatal("readiness contacted the token endpoint")
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("status was cacheable")
	}
}

func TestUnreadyStorageReturnsGeneric503AndLivenessStillWorks(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	f.storageCheck = func(context.Context) error { return errors.New("private/path/password-and-token") }
	w := f.request(t, "GET", "/readyz", "")
	if w.Code != 503 || strings.TrimSpace(w.Body.String()) != `{"ready":false}` {
		t.Fatal("broken storage reported ready")
	}
	if w := f.request(t, "GET", "/healthz", ""); w.Code != 200 {
		t.Fatal("readiness failure also failed liveness")
	}
	w = f.request(t, "GET", "/api/v1/system/status", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "private/") || strings.Contains(w.Body.String(), "password") {
		t.Fatal("internal failure details leaked")
	}
	if string(responseObject(t, w)["storage"]) != `"unavailable"` {
		t.Fatal("storage failure not reported")
	}
}

func TestUnavailableCredentialsAreNotRefreshedOrExposedByReadiness(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	if err := f.store.SaveAccount(t.Context(), tenantdb.SaveAccountParams{RefreshCipher: []byte("private-corrupt-credential")}); err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/readyz", "")
	if w.Code != 503 || strings.Contains(w.Body.String(), "private") {
		t.Fatal("invalid vault reported ready or leaked credentials")
	}
	if f.calls.Load() != 0 {
		t.Fatal("readiness attempted to repair credentials over the network")
	}
	state, err := f.store.Account(t.Context())
	if err != nil || state.Status != "ok" {
		t.Fatal("readiness mutated account state")
	}
}

func TestFirstAdminSetupIsReadyButDetailedDiagnosticsNeedLogin(t *testing.T) {
	f := testAccounts(t, "admin", "http://example.com")
	if w := f.request(t, "GET", "/readyz", ""); w.Code != 200 {
		t.Fatal("first admin setup was marked unready")
	}
	if w := f.request(t, "GET", "/api/v1/system/status", ""); w.Code != 401 {
		t.Fatal("diagnostics bypassed admin authentication")
	}
}

func TestReadinessHonorsRequestCancellationAndHasBoundedContext(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	f.storageCheck = func(ctx context.Context) error {
		if _, exists := ctx.Deadline(); !exists {
			t.Error("readiness has no deadline")
		}
		return ctx.Err()
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := httptest.NewRequestWithContext(ctx, "GET", "http://example.com/readyz", nil)
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatal("canceled readiness reported success")
	}
}

func TestMissingWebBuildIsUnreadyEvenWithHealthyLocalServices(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	srv, err := New(Options{Logger: slog.New(slog.DiscardHandler), Web: fstest.MapFS{},
		Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Vault: f.vault, CheckStorage: f.store.Check, Now: time.Now, Random: rand.Reader}})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com/readyz", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("missing web build reported ready")
	}
}
