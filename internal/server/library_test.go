package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

type testLibrary struct {
	annotation      library.Annotation
	annotationSaves int
	syncs           int
	err             error
}

func (*testLibrary) Current(context.Context) (library.Snapshot, error) {
	return library.Snapshot{SyncedAt: 1800000000000, Cards: []yoto.LibraryCard{{ID: "A", Title: "Invented story", Kind: "official"}}}, nil
}
func (l *testLibrary) Sync(ctx context.Context) (library.Snapshot, error) {
	l.syncs++
	if l.err != nil {
		return library.Snapshot{}, l.err
	}
	return l.Current(ctx)
}

func libraryFixture(t *testing.T, mode string) (*accountFixture, *testLibrary) {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	source := &testLibrary{}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players,
		AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Library: source,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return f, source
}

func TestLibraryRoutesRequireAccountAndNeverFetchOnGET(t *testing.T) {
	f, source := libraryFixture(t, "none")
	for _, request := range []struct{ method, path, body string }{{"GET", "/api/v1/library", ""}, {"POST", "/api/v1/library/sync", "{}"}} {
		w := f.request(t, request.method, request.path, request.body)
		var view LibraryView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Status != "not_linked" || len(view.Cards) != 0 || source.syncs != 0 {
			t.Fatal("unlinked account exposed library or contacted provider")
		}
	}
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api/v1/library", "")
	if w.Code != 200 || source.syncs != 0 || !strings.Contains(w.Body.String(), "Invented story") || !strings.Contains(w.Body.String(), `"added_at":null`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cache read fetched or lost unknown dates")
	}
	if w := f.request(t, "POST", "/api/v1/library/sync", "{}"); w.Code != 200 || source.syncs != 1 {
		t.Fatal("explicit sync failed")
	}
	assertInvalidLibrarySyncRequests(t, f, source)
}

func assertInvalidLibrarySyncRequests(t *testing.T, f *accountFixture, source *testLibrary) {
	t.Helper()
	for _, body := range []string{`{"unknown":1}`, `{`, `{} {}`} {
		if w := f.request(t, "POST", "/api/v1/library/sync", body); w.Code != 400 || source.syncs != 1 {
			t.Fatal("invalid body dispatched sync")
		}
	}
	source.err = library.ErrCooldown
	w := f.request(t, "POST", "/api/v1/library/sync", "{}")
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" {
		t.Fatal("missing cooldown response")
	}
	source.err = errors.New("private-token upstream-body")
	w = f.request(t, "POST", "/api/v1/library/sync", "{}")
	if w.Code != 503 || strings.Contains(w.Body.String(), "private-token") {
		t.Fatal("upstream details leaked")
	}
}

func TestLibraryRoutesRespectAdminHostAndOrigin(t *testing.T) {
	f, _ := libraryFixture(t, "admin")
	for _, path := range []string{"/api/v1/library", "/api/v1/library/contents", "/api/v1/library/sync"} {
		if w := f.request(t, "GET", path, ""); w.Code != 401 {
			t.Fatal("library bypassed admin authentication")
		}
	}
	f, source := libraryFixture(t, "none")
	for _, address := range []string{"http://attacker.test/api/v1/library", "http://example.com/api/v1/library/sync"} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", address, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://attacker.test")
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if (w.Code != 421 && w.Code != 403) || source.syncs != 0 {
			t.Fatal("untrusted request dispatched library sync")
		}
	}
}

func (*testLibrary) Contents(context.Context) (library.ContentIndex, error) {
	return library.ContentIndex{Titles: []library.ContentTitle{{CardID: "A", Chapter: 2, Track: 3, Title: "Hidden path"}}, IndexedCards: 1, TotalCards: 1}, nil
}
func TestLibraryContentsRequireLinkedAccountAndNeverSync(t *testing.T) {
	f, source := libraryFixture(t, "none")
	if w := f.request(t, "GET", "/api/v1/library/contents", ""); w.Code != 200 || strings.Contains(w.Body.String(), "Hidden path") {
		t.Fatal("unlinked contents exposed")
	}
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api/v1/library/contents", "")
	var index library.ContentIndex
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &index) != nil || len(index.Titles) != 1 || index.Titles[0].Track != 3 || source.syncs != 0 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("contents route fetched or lost descriptive metadata")
	}
}
