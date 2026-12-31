package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/instanceexport"
	"kitandbard/internal/library"
	"kitandbard/internal/players"
	"kitandbard/internal/server"
	"kitandbard/internal/storage"
	"kitandbard/internal/yoto"
)

type rejectRuntimeNetwork struct{ calls atomic.Int64 }

func (r *rejectRuntimeNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	r.calls.Add(1)
	return nil, errors.New("unexpected network request in startup/read fixture")
}

func persistenceFixture(t *testing.T, separated bool) (*storage.Runtime, appConfig) {
	t.Helper()
	if separated && runtime.GOOS != "linux" {
		t.Skip("public durable cutover requires Linux")
	}
	root := t.TempDir()
	store, err := storage.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	played := int64(1234)
	if err := store.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 1000, Cards: []yoto.LibraryCard{{ID: "A", Title: "Fixture story", Kind: "myo", PlayedAt: &played}}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SavePlayerSnapshots(t.Context(), []players.Record{{ID: "device-a", Name: "Fixture player", Model: "mini", Active: true}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHistory(t.Context(), []history.Entry{{ID: "entry-a", PlayerID: "device-a", CardID: "A", StartedAt: 1000, EndedAt: 2000}}, 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(root, "master.key")
	if err := os.WriteFile(key, bytes.Repeat([]byte{7}, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if separated {
		if _, err := storage.ActivateOwnerStores(t.Context(), storage.CutoverRequest{DataDir: root, MasterKeyFile: key}); err != nil {
			t.Fatal(err)
		}
	}
	r, err := storage.OpenRuntime(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	cfg, err := readConfig(t.Context(), func(name string) string {
		if name == "PUBLIC_HOSTS" {
			return "localhost"
		}
		return ""
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	return r, cfg
}

func TestRuntimeCompositionServesCombinedAndOwnerStores(t *testing.T) {
	for _, separated := range []bool{false, true} {
		name := "combined"
		if separated {
			name = "owners"
		}
		t.Run(name, func(t *testing.T) { testRuntimeHTTP(t, separated) })
	}
}

func testRuntimeHTTP(t *testing.T, separated bool) {
	t.Helper()
	stores, cfg := persistenceFixture(t, separated)
	logger := slog.New(slog.DiscardHandler)
	network := &rejectRuntimeNetwork{}
	controls, err := yoto.NewControls(t.Context(), yoto.ControlOptions{Policy: yoto.DefaultPolicy(), Now: time.Now,
		Wait: waitOutbound, Jitter: outboundJitter, Logger: logger, Transport: network})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = controls.Close(context.Background()) })
	cfg.oauth.HTTP, err = controls.Client("default")
	if err != nil {
		t.Fatal(err)
	}
	cfg.studioOAuth.HTTP = cfg.oauth.HTTP
	accounts, err := makeAccounts(t.Context(), bindAccountStores(stores), cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := accounts.Vault.Put(t.Context(), time.Now(), yoto.Token{AccessToken: "fixture-access", RefreshToken: "fixture-refresh", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	r, events, err := newRuntime(t.Context(), runtimeOptions{accounts: accounts, controls: controls, library: bindLibraryStores(stores),
		players: bindPlayerStores(stores), logger: logger, dataDir: filepath.Dir(cfg.keyPath), keyPath: cfg.keyPath, historyDays: cfg.historyDays})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(events.Close)
	accounts.Players, accounts.PlayerSettings, accounts.Commands = events, r.persistence, r.pool
	app, err := server.New(server.Options{Logger: logger, Accounts: accounts, Security: cfg.security,
		Web:  fstest.MapFS{"index.html": {Data: []byte(`<html><script id="kb-theme">void 0</script><script id="__KB_BOOT__" type="application/json">{}</script></html>`)}},
		Boot: server.Boot{Edition: "community", Version: "runtime-test"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/readyz", "/api/v1/setup/status", "/api/v1/players", "/api/v1/library", "/api/v1/battery/settings", "/api/v1/notifications", "/api/v1/instance/export", "/api/v1/history?from=1970-01-01T00:00:00Z&to=1970-01-02T00:00:00Z"} {
		reply := runtimeRequest(t, app, http.MethodGet, path, "")
		if reply.Code != http.StatusOK {
			t.Fatalf("%s: status %d body %s", path, reply.Code, reply.Body.String())
		}
		if path == "/api/v1/library" && (!strings.Contains(reply.Body.String(), `"played_at":1234`) || !strings.Contains(reply.Body.String(), "Fixture story")) {
			t.Fatal("library composition lost fixture metadata")
		}
	}
	assertRuntimeHTTPExport(t, app, separated)
	assertGiftReview(t, app, stores.PlayerLibrary())
	r.flush(t.Context(), logger)
	if network.calls.Load() != 0 {
		t.Fatal("startup/read/flush contacted provider")
	}
}

func runtimeRequest(t *testing.T, app *http.Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, "http://localhost:8080"+path, strings.NewReader(body))
	request.Header.Set("Sec-Fetch-Site", "same-origin") // as Kit & Bard's own pages send
	if method != http.MethodGet {
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://localhost:8080")
	}
	reply := httptest.NewRecorder()
	app.Handler.ServeHTTP(reply, request)
	return reply
}

func assertRuntimeHTTPExport(t *testing.T, app *http.Server, separated bool) {
	t.Helper()
	reply := runtimeRequest(t, app, http.MethodPost, "/api/v1/instance/export", `{"scope":"combined","sections":["shared.library","players.history"]}`)
	if reply.Code != http.StatusOK {
		t.Fatal("export failed", reply.Code, reply.Body.String())
	}
	var bundle instanceexport.Bundle
	if err := json.Unmarshal(reply.Body.Bytes(), &bundle); err != nil {
		t.Fatal(err)
	}
	if (bundle.Manifest.Consistency == instanceexport.OwnerConsistency) != separated {
		t.Fatal("export used wrong owner boundary")
	}
}

func TestSeparatedCompositionNeverCreatesReplacementKey(t *testing.T) {
	stores, cfg := persistenceFixture(t, true)
	if err := os.Remove(cfg.keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := makeAccounts(t.Context(), bindAccountStores(stores), cfg, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("missing active-layout key was replaced")
	}
	if _, err := os.Lstat(cfg.keyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("refused setup created a replacement key")
	}
}

func assertGiftReview(t *testing.T, app *http.Server, store *storage.PlayerLibrary) {
	t.Helper()
	card := yoto.LibraryCard{ID: "Gift", Title: "A surprise book", Kind: "official", CoverURL: "https://cdn.yoto.io/gift.png"}
	played := int64(3000) // Upstream timestamps cannot confirm a newly discovered gift.
	card.PlayedAt = &played
	if err := store.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 3000, Cards: []yoto.LibraryCard{card}}); err != nil {
		t.Fatal(err)
	}
	view := runtimeRequest(t, app, http.MethodGet, "/api/v1/library", "")
	body := view.Body.String()
	if view.Code != 200 || !strings.Contains(body, `"quarantine_enabled":true`) ||
		!strings.Contains(body, `"quarantined":[{"gift":{"id":"Gift","first_seen":3000}`) ||
		strings.Contains(body, card.Title) || strings.Contains(body, "gift.png") {
		t.Fatalf("gift escaped masking: %d %s", view.Code, body)
	}
	gift := `{"id":"Gift","first_seen":3000}`
	review := runtimeRequest(t, app, http.MethodPost, "/api/v1/library/quarantine/title", gift)
	if review.Code != 200 || !strings.Contains(review.Body.String(), card.Title) || strings.Contains(review.Body.String(), card.CoverURL) {
		t.Fatalf("explicit title review failed: %d %s", review.Code, review.Body.String())
	}
	released := runtimeRequest(t, app, http.MethodPost, "/api/v1/library/quarantine", `{"release":[`+gift+`]}`)
	if released.Code != 200 || !strings.Contains(released.Body.String(), card.Title) {
		t.Fatalf("release failed: %d %s", released.Code, released.Body.String())
	}
	held := runtimeRequest(t, app, http.MethodPost, "/api/v1/library/quarantine/hold", `{"cards":[`+gift+`]}`)
	if held.Code != 200 || strings.Contains(held.Body.String(), card.Title) || !strings.Contains(held.Body.String(), `"quarantined":[{"gift":{"id":"Gift"`) {
		t.Fatalf("manual hold failed: %d %s", held.Code, held.Body.String())
	}
	assertEmbargoAPI(t, app, gift)
}

func assertEmbargoAPI(t *testing.T, app *http.Server, gift string) {
	t.Helper()
	post := func(path, body string) *httptest.ResponseRecorder {
		return runtimeRequest(t, app, http.MethodPost, "/api/v1/library/embargo/"+path, body)
	}
	policy := post("policy", `{"scope":"myo","release":"delay","days":14}`)
	if policy.Code != 200 || !strings.Contains(policy.Body.String(), `"release":"delay","days":14`) {
		t.Fatal("policy update", policy.Code)
	}
	manual := `{"gift":` + gift + `,"expected":0,"release":"manual","date":""}`
	saved := post("card", manual)
	if saved.Code != 200 || !strings.Contains(saved.Body.String(), `"reveal_at":-1`) {
		t.Fatal("manual preload override", saved.Code)
	}
	if post("card", manual).Code != 409 {
		t.Fatal("stale override should conflict")
	}
	if post("card", `{"gift":`+gift+`,"expected":-1,"release":"date","date":"2000-01-01"}`).Code != 400 {
		t.Fatal("past reveal date accepted")
	}
	if post("policy", `{"scope":"purchased","release":"delay","days":0}`).Code != 400 {
		t.Fatal("invalid policy accepted")
	}
}
