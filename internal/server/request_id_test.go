package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kitandbard/internal/auth"
	"kitandbard/internal/reqid"
	"kitandbard/internal/storage"
)

func TestRequestCorrelationSetsHeaderContextAndLogsServerErrors(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	logger := slog.New(reqid.NewHandler(slog.NewJSONHandler(&logs, nil)))
	var seenID string
	h := requestCorrelation(logger, bytes.NewReader([]byte{1, 2, 3, 4, 5, 6, 7, 8}), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenID = RequestID(r.Context())
		logger.WarnContext(r.Context(), "storage timeout")
		apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/jukebox/secret-token-value", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	wantID := "0102030405060708"
	if got := rec.Header().Get("X-Request-ID"); got != wantID {
		t.Fatalf("X-Request-ID = %q, want %q", got, wantID)
	}
	if seenID != wantID {
		t.Fatalf("context RequestID = %q, want %q", seenID, wantID)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode 5xx body: %v", err)
	}
	if payload["error"] != "storage_unavailable" || payload["request_id"] != wantID {
		t.Fatalf("5xx JSON body = %v, want error + request_id=%s", payload, wantID)
	}
	out := logs.String()
	if !strings.Contains(out, `"request_id":"`+wantID+`"`) || !strings.Contains(out, `"error_code":"storage_unavailable"`) {
		t.Fatalf("5xx log missing request_id or error_code: %s", out)
	}
	if !strings.Contains(out, `"msg":"storage timeout"`) {
		t.Fatalf("handler log missing: %s", out)
	}
	if strings.Contains(out, "secret-token-value") || !strings.Contains(out, `"/jukebox/[REDACTED]"`) {
		t.Fatalf("jukebox secret was not redacted in log: %s", out)
	}
}

func TestRequestCorrelationKeeps4xxJSONCompactAndInjectsLocalOwnerPrincipal(t *testing.T) {
	t.Parallel()
	h := requestCorrelation(nil, bytes.NewReader([]byte{8, 7, 6, 5, 4, 3, 2, 1}), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		apiError(w, http.StatusForbidden, "not_allowed")
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/herald/v1/key", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Request-ID") != "0807060504030201" {
		t.Fatalf("missing X-Request-ID header: %q", rec.Header().Get("X-Request-ID"))
	}
	if strings.TrimSpace(rec.Body.String()) != `{"error":"not_allowed"}` {
		t.Fatalf("4xx body = %q, want compact error object", rec.Body.String())
	}

	var seenPrincipal auth.Principal
	a := &accountHandlers{opts: AccountOptions{AuthMode: auth.ModeNone}}
	boundary := a.apiBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := a.identity(r)
		if err != nil {
			t.Errorf("identity error in none mode: %v", err)
		}
		seenPrincipal = user
		w.WriteHeader(http.StatusNoContent)
	}))
	apiReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/players", nil)
	apiRec := httptest.NewRecorder()
	boundary.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusNoContent || seenPrincipal != auth.LocalOwner() {
		t.Fatalf("none-mode boundary code=%d principal=%+v, want 204 + LocalOwner", apiRec.Code, seenPrincipal)
	}
}

func TestPlayerEventsCountsDroppedFrames(t *testing.T) {
	t.Parallel()
	b, err := NewPlayerEvents("epoch-drop-test")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := b.subscribe("")
	if err != nil {
		t.Fatal(err)
	}
	defer b.unsubscribe(sub)

	// Fill the 32-slot buffer plus one overflow publication without draining.
	for i := 0; i < 40; i++ {
		vol := int64(i)
		b.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: "p1", Volume: &vol}}})
	}
	if got := b.Dropped(); got == 0 {
		t.Fatal("expected Dropped() > 0 after overflowing subscriber queue")
	}
}

func TestRequestCorrelationPropagatesIntoStorageFailureLogs(t *testing.T) {
	t.Parallel()
	var logs bytes.Buffer
	logger := slog.New(reqid.NewHandler(slog.NewJSONHandler(&logs, nil)))

	store, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.SetLogger(logger)
	// Close the store so Check(ctx) fails inside internal/storage during the HTTP request.
	if err := store.Close(t.Context()); err != nil {
		t.Fatal(err)
	}

	h := requestCorrelation(logger, bytes.NewReader([]byte{0xaa, 0xbb, 0xcc, 0xdd, 1, 2, 3, 4}), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := store.Check(r.Context()); err != nil {
			apiError(w, http.StatusServiceUnavailable, "storage_unavailable")
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	wantID := "aabbccdd01020304"
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := rec.Header().Get("X-Request-ID"); got != wantID {
		t.Fatalf("X-Request-ID = %q, want %q", got, wantID)
	}
	out := logs.String()
	if !strings.Contains(out, `"msg":"storage operation failed"`) || !strings.Contains(out, `"request_id":"`+wantID+`"`) {
		t.Fatalf("storage failure log missing propagated request_id %s: %s", wantID, out)
	}
}
