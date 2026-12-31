package checkin_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/checkin"
)

type memoryStore struct {
	mu  sync.Mutex
	rec checkin.Record
}

func (m *memoryStore) Load(_ context.Context) (checkin.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rec, nil
}

func (m *memoryStore) Save(_ context.Context, rec checkin.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rec = rec
	return nil
}

type captureReceiver struct {
	server      *httptest.Server
	mu          sync.Mutex
	postBodies  []string
	postUA      string
	deletePaths []string
}

func newCaptureReceiver(t *testing.T) *captureReceiver {
	t.Helper()
	rec := &captureReceiver{}
	rec.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		switch r.Method {
		case http.MethodPost:
			rec.postUA = r.Header.Get("User-Agent")
			raw, _ := io.ReadAll(r.Body)
			rec.postBodies = append(rec.postBodies, string(raw))
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			rec.deletePaths = append(rec.deletePaths, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(rec.server.Close)
	return rec
}

var uuidV4Re = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func assertValidPayload(t *testing.T, wireBody string) string {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(wireBody), &decoded); err != nil {
		t.Fatalf("invalid JSON body: %v", err)
	}
	if len(decoded) != 5 {
		t.Fatalf("expected strictly 5 payload keys, got %d: %v", len(decoded), decoded)
	}
	installID, _ := decoded["install_id"].(string)
	if !uuidV4Re.MatchString(installID) {
		t.Fatalf("expected random UUIDv4 install_id, got %q", installID)
	}
	if decoded["version"] != "0.1.0" || decoded["arch"] != "amd64" || decoded["origin_mode"] != "lan_http" {
		t.Fatalf("unexpected payload values: %v", decoded)
	}
	return installID
}

func TestDisabledServiceMakesZeroOutboundRequests(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	svc, err := checkin.New(checkin.Options{
		Store:      &memoryStore{},
		Endpoint:   srv.URL + "/v1/checkin",
		Version:    "0.1.0",
		Modules:    map[string]string{"players": "0.1.0", "studio": "0.1.0"},
		Arch:       "arm64",
		OriginMode: "https",
		Client:     srv.Client(),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sent, err := svc.SendIfDue(t.Context())
	if err != nil || sent {
		t.Fatalf("expected disabled SendIfDue=(false, nil), got (%v, %v)", sent, err)
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("disabled check-in made %d outbound requests; want 0", got)
	}
	st, err := svc.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Enabled || st.LastSentAt != 0 || st.LastPayloadJSON != "" {
		t.Fatalf("unexpected disabled status: %+v", st)
	}
	if !strings.Contains(st.PreviewJSON, checkin.PreviewInstallIDPlaceholder) {
		t.Fatalf("expected placeholder install_id in disabled preview, got:\n%s", st.PreviewJSON)
	}
}

func TestEnableSendAndOptOutLifecycle(t *testing.T) {
	capSrv := newCaptureReceiver(t)
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	svc, err := checkin.New(checkin.Options{
		Store:      &memoryStore{},
		Endpoint:   capSrv.server.URL + "/v1/checkin",
		Version:    "v0.1.0",
		Modules:    map[string]string{"players": "0.1.0", "studio": "0.1.0"},
		Arch:       "amd64",
		OriginMode: "lan_http",
		Client:     capSrv.server.Client(),
		Now:        func() time.Time { return now },
		Interval:   7 * 24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	st, err := svc.SetEnabled(t.Context(), true)
	if err != nil || !st.Enabled {
		t.Fatalf("SetEnabled(true): %+v, %v", st, err)
	}
	if sent, sendErr := svc.SendIfDue(t.Context()); sendErr != nil || !sent {
		t.Fatalf("first SendIfDue: got (%v, %v), want (true, nil)", sent, sendErr)
	}

	now = now.Add(24 * time.Hour)
	if sent, sendErr := svc.SendIfDue(t.Context()); sendErr != nil || sent {
		t.Fatalf("mid-week SendIfDue: got (%v, %v), want (false, nil)", sent, sendErr)
	}

	capSrv.mu.Lock()
	bodies, gotUA := append([]string(nil), capSrv.postBodies...), capSrv.postUA
	capSrv.mu.Unlock()
	if len(bodies) != 1 || gotUA != "" {
		t.Fatalf("unexpected POST capture: count=%d ua=%q", len(bodies), gotUA)
	}
	wireBody := bodies[0]
	installID := assertValidPayload(t, wireBody)
	assertAfterSend(t, svc, wireBody)

	offStatus, err := svc.SetEnabled(t.Context(), false)
	if err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	assertOptOutCleared(t, offStatus, capSrv, installID)
}

func assertAfterSend(t *testing.T, svc *checkin.Service, wireBody string) {
	t.Helper()
	afterSend, err := svc.Status(t.Context())
	if err != nil || afterSend.LastStatus != "ok" || afterSend.LastSentAt == 0 {
		t.Fatalf("unexpected status after send: %+v, %v", afterSend, err)
	}
	if afterSend.LastPayloadJSON != wireBody || afterSend.PreviewJSON != wireBody {
		t.Fatalf("saved/preview JSON must match wire body verbatim")
	}
}

func assertOptOutCleared(t *testing.T, offStatus checkin.Status, capSrv *captureReceiver, installID string) {
	t.Helper()
	if offStatus.Enabled || offStatus.LastSentAt != 0 || offStatus.LastPayloadJSON != "" || offStatus.LastStatus != "" {
		t.Fatalf("expected cleared state on opt-out, got %+v", offStatus)
	}
	capSrv.mu.Lock()
	deletes := append([]string(nil), capSrv.deletePaths...)
	capSrv.mu.Unlock()
	wantDelete := "/v1/checkin/" + installID
	if len(deletes) != 1 || deletes[0] != wantDelete {
		t.Fatalf("expected DELETE %q, got %v", wantDelete, deletes)
	}
}

func TestServerFailureRecordsErrorWithoutRetrying(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	svc, err := checkin.New(checkin.Options{
		Store:      &memoryStore{},
		Endpoint:   srv.URL + "/v1/checkin",
		Version:    "dev",
		Modules:    map[string]string{"players": "0.1.0"},
		Arch:       "arm64",
		OriginMode: "loopback",
		Client:     srv.Client(),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := svc.SetEnabled(t.Context(), true); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	sent, err := svc.SendIfDue(t.Context())
	if !sent || err == nil {
		t.Fatalf("expected (true, error) on 500, got (%v, %v)", sent, err)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("expected strictly 1 attempt (no retries), got %d", got)
	}
	st, err := svc.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.LastStatus != "error" || st.LastSentAt != 0 || st.LastPayloadJSON != "" {
		t.Fatalf("unexpected error status: %+v", st)
	}
	if !strings.Contains(st.PreviewJSON, `"0.0.0-dev"`) {
		t.Fatalf("expected normalized dev version 0.0.0-dev in preview, got:\n%s", st.PreviewJSON)
	}
}

func TestClassifyOriginMode(t *testing.T) {
	cases := map[string]string{
		"http://localhost:8080":      "loopback",
		"http://127.0.0.1:8080":      "loopback",
		"http://[::1]:8080":          "loopback",
		"http://192.168.1.50:8080":   "lan_http",
		"http://kitandbard.local:80": "lan_http",
		"https://home.example.com":   "https",
		"https://localhost:8443":     "https",
		"":                           "loopback",
	}
	for input, want := range cases {
		if got := checkin.ClassifyOriginMode(input); got != want {
			t.Errorf("ClassifyOriginMode(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestOptOutUnconfirmed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer server.Close()
	store := &memoryStore{}
	svc, err := checkin.New(checkin.Options{Store: store, Endpoint: server.URL, Client: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SetEnabled(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	off, err := svc.SetEnabled(t.Context(), false)
	if err != nil || off.Enabled || off.LastStatus != "delete_unconfirmed" {
		t.Fatal("expected local opt-out with remote warning", err)
	}
	rec, err := store.Load(t.Context())
	if err != nil || rec.InstallID != "" || rec.Enabled {
		t.Fatal("identifier retained", err)
	}
}
