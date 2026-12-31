package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"kitandbard/internal/artwork"
	"kitandbard/internal/hardware"
	"kitandbard/internal/history"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
	"kitandbard/internal/storage"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

func TestLocalDisconnectFencesInFlightOAuthCallbackAndKeepsOtherGrant(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	exchangeEntered := make(chan struct{})
	releaseExchange := make(chan struct{})

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(exchangeEntered)
		<-releaseExchange
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"late-access","refresh_token":"late-refresh","expires_in":3600}`))
	}))
	t.Cleanup(tokenServer.Close)

	srv, playersVault, studioVault := makeDisconnectTestServer(t, tokenServer)
	state, cookies := startTestConnect(t, srv, "players")

	callbackDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		cbReq := httptest.NewRequestWithContext(ctx, "GET", "https://home.example/yoto/callback?code=abc&state="+url.QueryEscape(state), nil)
		cbReq.Header.Set("Sec-Fetch-Site", "same-origin")
		for _, c := range cookies {
			cbReq.AddCookie(c)
		}
		cbW := httptest.NewRecorder()
		srv.Handler.ServeHTTP(cbW, cbReq)
		callbackDone <- cbW
	}()

	<-exchangeEntered
	if discW := postPrivacyJSON(t, srv, "/api/v1/yoto/disconnect", DisconnectRequest{App: "players"}); discW.Code != http.StatusOK {
		t.Fatalf("disconnect failed: %d %s", discW.Code, discW.Body.String())
	}

	close(releaseExchange)
	cbW := <-callbackDone
	if cbW.Code != http.StatusSeeOther || cbW.Header().Get("Location") != "/?account=failed" {
		t.Fatalf("late callback was not fenced: code=%d loc=%q", cbW.Code, cbW.Header().Get("Location"))
	}
	assertVaultStatus(t, playersVault, "not_linked")
	assertVaultStatus(t, studioVault, "ok")
}

func makeDisconnectTestServer(t *testing.T, tokenServer *httptest.Server) (*http.Server, *vault.Vault, *vault.Vault) {
	t.Helper()
	ctx := t.Context()
	store, err := storage.OpenRuntimeModules(ctx, t.TempDir(), modules.Both)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	key := make([]byte, 32)
	playersOAuth := yoto.OAuth{ClientID: "players-client", RedirectURI: "https://home.example/yoto/callback", Scope: yoto.ScopesPlayers, LoginBase: tokenServer.URL, HTTP: tokenServer.Client()}
	studioOAuth := yoto.OAuth{ClientID: "studio-client", RedirectURI: "https://home.example/yoto/callback", Scope: yoto.ScopesStudio, LoginBase: tokenServer.URL, HTTP: tokenServer.Client()}
	playersVault, err := vault.New(ctx, vault.Options{Repository: store.Account, OAuth: playersOAuth, Key: key, Random: rand.Reader, ClientID: playersOAuth.ClientID, Redirect: playersOAuth.RedirectURI})
	if err != nil {
		t.Fatal(err)
	}
	studioVault, err := vault.New(ctx, vault.Options{Repository: store.Account.Grant(storage.GrantStudio), OAuth: studioOAuth, Key: key, Random: rand.Reader, ClientID: studioOAuth.ClientID, Redirect: studioOAuth.RedirectURI})
	if err != nil {
		t.Fatal(err)
	}
	if err := studioVault.Put(ctx, time.Now(), yoto.Token{AccessToken: "st-a", RefreshToken: "st-r", Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	srv, err := New(Options{
		Logger:   slog.New(slog.DiscardHandler),
		Web:      fstest.MapFS{"index.html": {Data: []byte(`<script id="kb-theme"></script><script id="__KB_BOOT__" type="application/json">{}</script>`)}},
		Security: SecurityOptions{PublicURL: "https://home.example"},
		Accounts: &AccountOptions{
			Modules: modules.Both, AuthMode: "none", Vault: playersVault, OAuth: playersOAuth,
			StudioVault: studioVault, StudioOAuth: studioOAuth, CheckStorage: store.Check, Now: time.Now, Random: rand.Reader,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv, playersVault, studioVault
}

func startTestConnect(t *testing.T, srv *http.Server, app string) (string, []*http.Cookie) {
	t.Helper()
	w := postPrivacyJSON(t, srv, "/api/v1/yoto/connect", map[string]string{"app": app})
	if w.Code != http.StatusOK {
		t.Fatalf("connect failed: %d %s", w.Code, w.Body.String())
	}
	var authURL AuthorizationURL
	if err := json.Unmarshal(w.Body.Bytes(), &authURL); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(authURL.URL)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query().Get("state"), w.Result().Cookies()
}

func assertVaultStatus(t *testing.T, v *vault.Vault, want string) {
	t.Helper()
	got, err := v.Status(t.Context())
	if err != nil || got != want {
		t.Fatalf("vault status = %q (%v), want %q", got, err, want)
	}
}

func postPrivacyJSON(t *testing.T, srv *http.Server, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequestWithContext(t.Context(), "POST", "https://home.example"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://home.example")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, req)
	return w
}

func TestDataSummarySelectiveDeleteForgetAndResetEndpoints(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	snapDir := filepath.Join(dir, "config-snapshots")
	var shutdownCalled atomic.Bool
	srv := makeDataPrivacyEndpointServer(t, dir, snapDir, &shutdownCalled)

	assertDataSummaryEndpoint(t, srv)
	assertSelectiveDeleteEndpoint(t, srv)
	assertForgetPlayerEndpoint(t, srv, snapDir)
	assertResetEndpoint(t, srv, dir, &shutdownCalled)
}

func makeDataPrivacyEndpointServer(t *testing.T, dir, snapDir string, shutdownCalled *atomic.Bool) *http.Server {
	t.Helper()
	ctx := t.Context()
	store, err := storage.OpenRuntimeModules(ctx, dir, modules.Both)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	if err := store.Players.SavePlayerSnapshots(ctx, []players.Record{{ID: "p1", Name: "Bedroom", Model: "v3", Active: true}}); err != nil {
		t.Fatal(err)
	}
	if err := store.Players.SaveHistory(ctx, []history.Entry{{ID: "h1", PlayerID: "p1", CardID: "c1", StartedAt: 1000, EndedAt: 2000}}, 0); err != nil {
		t.Fatal(err)
	}
	if err := hardware.SaveSnapshot(ctx, snapDir, "p1", time.Unix(1700000000, 0), yoto.DeviceConfig{"dayTime": json.RawMessage(`"07:00"`)}); err != nil {
		t.Fatal(err)
	}
	cache, err := artwork.New(ctx, artwork.Options{Root: filepath.Join(dir, "artwork"), Fetch: func(context.Context, string) ([]byte, error) { return nil, nil }, Now: time.Now, Limit: 8 << 20})
	if err != nil {
		t.Fatal(err)
	}
	playersVault, studioVault := makeTestSupportVaults(t, store, modules.Both)
	srv, err := New(Options{
		Logger:   slog.New(slog.DiscardHandler),
		Web:      fstest.MapFS{"index.html": {Data: []byte(`<script id="kb-theme"></script><script id="__KB_BOOT__" type="application/json">{}</script>`)}},
		Security: SecurityOptions{PublicURL: "https://home.example"},
		Accounts: &AccountOptions{
			Modules: modules.Both, AuthMode: "none", Vault: playersVault, StudioVault: studioVault,
			CheckStorage: store.Check, Artwork: cache, Now: time.Now, Random: rand.Reader,
			DataPrivacy: DataPrivacyOptions{
				Store: store, ClearArtwork: cache.Clear,
				CountSnapshots:   func(c context.Context, id string) (int, error) { return hardware.CountPlayerSnapshots(c, snapDir, id) },
				ForgetSnapshots:  func(c context.Context, id string) (int, error) { return hardware.ForgetPlayerSnapshots(c, snapDir, id) },
				HistoryRetention: func(context.Context) int { return 365 },
				StageReset:       func(c context.Context, now time.Time) error { return storage.WriteResetPending(c, dir, now) },
				RequestShutdown:  func() { shutdownCalled.Store(true) },
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func assertDataSummaryEndpoint(t *testing.T, srv *http.Server) {
	t.Helper()
	sumReq := httptest.NewRequestWithContext(t.Context(), "GET", "https://home.example/api/v1/data/summary", nil)
	sumReq.Header.Set("Sec-Fetch-Site", "same-origin")
	sumW := httptest.NewRecorder()
	srv.Handler.ServeHTTP(sumW, sumReq)
	if sumW.Code != http.StatusOK {
		t.Fatalf("summary = %d %s", sumW.Code, sumW.Body.String())
	}
	var summary DataSummary
	if err := json.Unmarshal(sumW.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Players) != 1 || summary.Players[0].HistoryCount != 1 || summary.Players[0].SnapshotCount != 1 {
		t.Fatalf("unexpected summary players: %+v", summary.Players)
	}
}

func assertSelectiveDeleteEndpoint(t *testing.T, srv *http.Server) {
	t.Helper()
	prevW := postPrivacyJSON(t, srv, "/api/v1/data/delete/preview", DataDeletePreviewRequest{Kind: "history", PlayerID: "p1"})
	if prevW.Code != http.StatusOK {
		t.Fatalf("delete preview = %d %s", prevW.Code, prevW.Body.String())
	}
	var delPrev DataDeletePreview
	_ = json.Unmarshal(prevW.Body.Bytes(), &delPrev)
	if delPrev.Count != 1 || delPrev.Token == "" {
		t.Fatalf("unexpected delete preview: %+v", delPrev)
	}
	if delW := postPrivacyJSON(t, srv, "/api/v1/data/delete", DataDeleteRequest{Token: delPrev.Token}); delW.Code != http.StatusOK {
		t.Fatalf("delete apply = %d %s", delW.Code, delW.Body.String())
	}
	if replayW := postPrivacyJSON(t, srv, "/api/v1/data/delete", DataDeleteRequest{Token: delPrev.Token}); replayW.Code != http.StatusConflict {
		t.Fatalf("replayed delete token = %d, want 409", replayW.Code)
	}
}

func assertForgetPlayerEndpoint(t *testing.T, srv *http.Server, snapDir string) {
	t.Helper()
	fPrevW := postPrivacyJSON(t, srv, "/api/v1/data/forget-player/preview", ForgetPlayerPreviewRequest{PlayerID: "p1"})
	if fPrevW.Code != http.StatusOK {
		t.Fatalf("forget preview = %d %s", fPrevW.Code, fPrevW.Body.String())
	}
	var fPrev ForgetPlayerPreview
	_ = json.Unmarshal(fPrevW.Body.Bytes(), &fPrev)
	if fApplyW := postPrivacyJSON(t, srv, "/api/v1/data/forget-player", ForgetPlayerRequest{Token: fPrev.Token}); fApplyW.Code != http.StatusOK {
		t.Fatalf("forget apply = %d %s", fApplyW.Code, fApplyW.Body.String())
	}
	if n, err := hardware.CountPlayerSnapshots(t.Context(), snapDir, "p1"); err != nil || n != 0 {
		t.Fatalf("player snapshots survived forget: %d, %v", n, err)
	}
}

func assertResetEndpoint(t *testing.T, srv *http.Server, dir string, shutdownCalled *atomic.Bool) {
	t.Helper()
	for _, bad := range []string{"", "reset", "i understand. reset my data"} {
		if w := postPrivacyJSON(t, srv, "/api/v1/data/reset", ResetDataRequest{Phrase: bad}); w.Code != http.StatusBadRequest {
			t.Fatalf("bad phrase %q accepted: %d", bad, w.Code)
		}
	}
	if resetW := postPrivacyJSON(t, srv, "/api/v1/data/reset", ResetDataRequest{Phrase: storage.ResetConfirmPhrase}); resetW.Code != http.StatusOK {
		t.Fatalf("reset = %d %s", resetW.Code, resetW.Body.String())
	}
	if _, err := os.Lstat(filepath.Join(dir, storage.ResetPendingFile)); err != nil {
		t.Fatalf("reset marker not staged: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && !shutdownCalled.Load() {
		time.Sleep(15 * time.Millisecond)
	}
	if !shutdownCalled.Load() {
		t.Fatal("reset did not request clean server shutdown")
	}
}
