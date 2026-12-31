package server

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/relationships"
	"kitandbard/internal/yoto"
)

func relationshipFixture(t *testing.T, mode string) *accountFixture {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Library: &testLibrary{}, Relationships: f.store}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.vault.Put(t.Context(), time.Now(), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 1000, Cards: []yoto.LibraryCard{{ID: "A", Title: "Story", Kind: "official"}, {ID: "B", Title: "My story", Kind: "myo"}}}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRelationshipRoutesAndStaleEdits(t *testing.T) {
	f := relationshipFixture(t, "none")
	w := f.request(t, "GET", "/api/v1/cards/A/relationships", "")
	var view relationships.RelationshipView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Revision != 0 {
		t.Fatal(w.Code, w.Body)
	}
	body := `{"revision":0,"action":"link","target_id":"B"}`
	w = f.request(t, "PUT", "/api/v1/cards/A/relationships", body)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Versions) != 1 {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/cards/A/relationships", body); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := f.request(t, "GET", "/api/v1/cards/B/relationships", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"A"`) {
		t.Fatal(w.Code, w.Body)
	}
	for _, body := range []string{`{"action":"unlink"}`, `{"revision":1,"action":"link","target_id":"A"}`, `{"revision":1,"action":"series","setting":{"mode":"local","title":"S","position":1.5}}`, `{"revision":1,"action":"unlink","unknown":true}`} {
		if w := f.request(t, "PUT", "/api/v1/cards/A/relationships", body); w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("local relationships contacted provider")
	}
}

func TestRelationshipRoutesRetainRequestProtections(t *testing.T) {
	f := relationshipFixture(t, "admin")
	if w := f.request(t, "GET", "/api/v1/cards/A/relationships", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	f = relationshipFixture(t, "none")
	for _, address := range []string{"http://attacker.test/api/v1/cards/A/relationships", "http://example.com/api/v1/cards/A/relationships"} {
		r := httptest.NewRequestWithContext(t.Context(), "PUT", address, strings.NewReader(`{"revision":0,"action":"unlink"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://attacker.test")
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != 421 && w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
	if w := f.request(t, "GET", "/api/v1/cards/Missing/relationships", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
}
