package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/checkin"
	"kitandbard/internal/modules"
)

type fakeCheckinStore struct {
	rec checkin.Record
}

func (f *fakeCheckinStore) Load(_ context.Context) (checkin.Record, error) { return f.rec, nil }
func (f *fakeCheckinStore) Save(_ context.Context, r checkin.Record) error { f.rec = r; return nil }

func mustDecodeCheckinStatus(t *testing.T, w *httptest.ResponseRecorder) CheckinStatus {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", w.Code, w.Body.String())
	}
	var st CheckinStatus
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode CheckinStatus: %v", err)
	}
	return st
}

func TestSystemCheckinRoutes(t *testing.T) {
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer receiver.Close()

	svc, err := checkin.New(checkin.Options{
		Store:      &fakeCheckinStore{},
		Endpoint:   receiver.URL + "/v1/checkin",
		Version:    "0.1.0",
		Modules:    map[string]string{"players": "0.1.0", "studio": "0.1.0"},
		Arch:       "amd64",
		OriginMode: "loopback",
		Client:     receiver.Client(),
	})
	if err != nil {
		t.Fatalf("checkin.New: %v", err)
	}

	f := testAccounts(t, "none", "http://example.com")
	f.srv, err = New(Options{
		Logger:   slog.New(slog.DiscardHandler),
		Web:      builtApp(),
		Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{
			Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault,
			Now: time.Now, Random: strings.NewReader("unused"), Checkin: svc,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	st := mustDecodeCheckinStatus(t, f.request(t, "GET", "/api/v1/system/checkin", ""))
	if st.Enabled || !st.EndpointConfigured || st.WorkerURL != checkin.WorkerRepoURL {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	for _, body := range []string{`{"enabled":"yes"}`, `{"enabled":true,"extra":1}`} {
		if bad := f.request(t, "PUT", "/api/v1/system/checkin", body); bad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", body, bad.Code)
		}
	}

	st = mustDecodeCheckinStatus(t, f.request(t, "PUT", "/api/v1/system/checkin", `{"enabled":true}`))
	if !st.Enabled || strings.Contains(st.PreviewJSON, checkin.PreviewInstallIDPlaceholder) {
		t.Fatalf("expected enabled with real UUID preview, got %+v", st)
	}

	st = mustDecodeCheckinStatus(t, f.request(t, "PUT", "/api/v1/system/checkin", `{"enabled":false}`))
	if st.Enabled || st.LastPayloadJSON != "" {
		t.Fatalf("expected disabled cleared status, got %+v", st)
	}
}

func TestSystemCheckinRequiresAdminInAdminMode(t *testing.T) {
	f := testAccounts(t, "admin", "http://example.com")
	if w := f.request(t, "GET", "/api/v1/system/checkin", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET = %d, want 401", w.Code)
	}
	if w := f.request(t, "PUT", "/api/v1/system/checkin", `{"enabled":true}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated PUT = %d, want 401", w.Code)
	}
}
