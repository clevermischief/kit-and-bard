package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

type memoryOAuthStore struct {
	state yoto.OAuthOverrides
}

func (m *memoryOAuthStore) LoadOAuthOverrides(_ context.Context) (yoto.OAuthOverrides, error) {
	return m.state, nil
}

func (m *memoryOAuthStore) SaveOAuthOverrides(_ context.Context, next yoto.OAuthOverrides) error {
	m.state = next
	return nil
}

func newOAuthSettingsFixture(t *testing.T) *accountFixture {
	t.Helper()
	store, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"access_token":"private-access","refresh_token":"private-refresh","expires_in":3600}`)
	}))
	t.Cleanup(upstream.Close)

	public := "http://example.com"
	env := yoto.OAuthEnvConfig{PublicURL: public, PlayersClientID: "env-players", StudioClientID: "env-studio"}
	resolved, err := yoto.ResolveOAuth(env, yoto.OAuthOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	playersOAuth := yoto.OAuth{HTTP: upstream.Client(), ClientID: resolved.Players.ClientID, RedirectURI: resolved.Players.RedirectURI, Scope: yoto.ScopesPlayers, LoginBase: upstream.URL}
	studioOAuth := yoto.OAuth{HTTP: upstream.Client(), ClientID: resolved.Studio.ClientID, RedirectURI: resolved.Studio.RedirectURI, Scope: yoto.ScopesStudio, LoginBase: upstream.URL}

	key := make([]byte, 32)
	playersVault, err := vault.New(t.Context(), vault.Options{Repository: store, OAuth: playersOAuth, Key: key, Random: rand.Reader, ClientID: playersOAuth.ClientID, Redirect: playersOAuth.RedirectURI})
	if err != nil {
		t.Fatal(err)
	}
	studioVault, err := vault.New(t.Context(), vault.Options{Repository: store.Grant(storage.GrantStudio), OAuth: studioOAuth, Key: key, Random: rand.Reader, ClientID: studioOAuth.ClientID, Redirect: studioOAuth.RedirectURI})
	if err != nil {
		t.Fatal(err)
	}

	srv, err := New(Options{
		Logger:   slog.New(slog.DiscardHandler),
		Web:      builtApp(),
		Security: SecurityOptions{PublicURL: public, PublicHosts: []string{"example.com", "localhost"}},
		Accounts: &AccountOptions{
			Modules:      modules.Both,
			AuthMode:     "none",
			Vault:        playersVault,
			OAuth:        playersOAuth,
			StudioVault:  studioVault,
			StudioOAuth:  studioOAuth,
			Now:          func() time.Time { return time.Unix(1_700_000_000, 0) },
			Random:       rand.Reader,
			CheckStorage: store.Check,
			OAuthConfig:  OAuthSettingsOptions{Env: env, Store: &memoryOAuthStore{}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &accountFixture{srv: srv, store: store, vault: playersVault, studio: studioVault}
}

func TestOAuthSettingsOverrideAndReconfigure(t *testing.T) {
	f := newOAuthSettingsFixture(t)
	if err := f.vault.Put(t.Context(), time.Unix(1_700_000_000, 0), yoto.Token{
		AccessToken:  "old-access",
		RefreshToken: "old-refresh",
		Expiry:       time.Unix(1_700_003_600, 0),
	}); err != nil {
		t.Fatal(err)
	}

	bad := f.request(t, "PUT", "/api/v1/system/oauth", `{"players_mode":"custom","players_client_id":"","studio_mode":"inherit","studio_client_id":"","custom_redirect_uri":""}`, nil)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("empty custom client ID status = %d, want 400", bad.Code)
	}

	w := f.request(t, "PUT", "/api/v1/system/oauth",
		`{"players_mode":"default","players_client_id":"","studio_mode":"custom","studio_client_id":"custom-studio-123","custom_redirect_uri":""}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT /api/v1/system/oauth status = %d body=%s", w.Code, w.Body.String())
	}
	var view OAuthSettingsView
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	assertOAuthUpdatedView(t, view)
	assertOAuthSetupAndConnect(t, f)
}

func assertOAuthUpdatedView(t *testing.T, view OAuthSettingsView) {
	t.Helper()
	if view.EffectivePlayersClientID != yoto.DefaultPlayersClientID || view.EffectivePlayersCallback != yoto.DefaultCallbackRelayURL {
		t.Fatalf("unexpected Players effective view: %+v", view)
	}
	if view.EffectiveStudioClientID != "custom-studio-123" || view.EffectiveStudioCallback != "https://example.com/yoto/callback" {
		t.Fatalf("unexpected Studio effective view: %+v", view)
	}
	if len(view.ReauthRequired) != 1 || view.ReauthRequired[0] != "players" {
		t.Fatalf("expected reauth_required=[players], got %v", view.ReauthRequired)
	}
}

func assertOAuthSetupAndConnect(t *testing.T, f *accountFixture) {
	t.Helper()
	sw := f.request(t, "GET", "/api/v1/setup/status", "", nil)
	var setup SetupStatus
	if err := json.Unmarshal(sw.Body.Bytes(), &setup); err != nil {
		t.Fatal(err)
	}
	if !setup.UsingRelay || setup.Paste {
		t.Fatalf("Players setup status should use relay without paste: %+v", setup)
	}
	if setup.StudioUsingRelay || !setup.StudioPaste {
		t.Fatalf("Studio setup status should require paste on LAN HTTP custom app: %+v", setup)
	}
	_, _, authURL := beginAppOAuth(t, f, `{"app":"players"}`, nil)
	q, _ := url.ParseQuery(authURL.RawQuery)
	if q.Get("client_id") != yoto.DefaultPlayersClientID || q.Get("redirect_uri") != yoto.DefaultCallbackRelayURL {
		t.Fatalf("Players authorize URL did not use updated settings: %s", authURL.String())
	}
}
