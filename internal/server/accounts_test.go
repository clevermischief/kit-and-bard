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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/auth"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

type accountFixture struct {
	srv          *http.Server
	store        *storage.Store
	local        *auth.Service
	code         string
	calls        atomic.Int32
	storageCheck func(context.Context) error
	vault        *vault.Vault
	studio       *vault.Vault
	exchanged    atomic.Value // client_id of the last code exchange
}

func testAccounts(t *testing.T, mode, public string, sources ...*PlayerEvents) *accountFixture {
	t.Helper()
	f := &accountFixture{}
	store, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.store = store
	t.Cleanup(func() {
		if err := store.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	now := func() time.Time { return time.Unix(1800000000, 0) }
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("code_verifier") == "" || r.Form.Get("grant_type") != "authorization_code" {
			t.Error("missing PKCE verifier or unexpected grant")
		}
		f.exchanged.Store(r.Form.Get("client_id"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"access_token":"private-access","refresh_token":"private-refresh","expires_in":3600}`)
	}))
	t.Cleanup(upstream.Close)
	oauth := yoto.OAuth{HTTP: upstream.Client(), ClientID: "self-hoster-client", LoginBase: upstream.URL,
		RedirectURI: public + "/yoto/callback", Scope: yoto.ScopesPlayers}
	studioOAuth := oauth
	studioOAuth.ClientID, studioOAuth.Scope = "studio-client", yoto.ScopesStudio
	key := make([]byte, 32)
	v, err := vault.New(t.Context(), vault.Options{Repository: store, OAuth: oauth, Key: key,
		Random: rand.Reader, ClientID: oauth.ClientID, Redirect: oauth.RedirectURI})
	if err != nil {
		t.Fatal(err)
	}
	f.vault = v
	f.studio, err = vault.New(t.Context(), vault.Options{Repository: store.Grant(storage.GrantStudio), OAuth: studioOAuth, Key: key,
		Random: rand.Reader, ClientID: studioOAuth.ClientID, Redirect: studioOAuth.RedirectURI})
	if err != nil {
		t.Fatal(err)
	}
	f.local, f.code, err = auth.New(t.Context(), auth.Options{Users: store, Sessions: store, SessionAdmin: store, Random: rand.Reader, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	var players *PlayerEvents
	if len(sources) > 0 {
		players = sources[0]
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(),
		Security: SecurityOptions{PublicURL: public}, Accounts: &AccountOptions{Modules: modules.Both, AuthMode: mode,
			Local: f.local, Vault: v, OAuth: oauth, StudioVault: f.studio, StudioOAuth: studioOAuth, Now: now, Random: rand.Reader, Players: players, CheckStorage: func(ctx context.Context) error {
				if f.storageCheck != nil {
					return f.storageCheck(ctx)
				}
				return store.Check(ctx)
			}}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *accountFixture) request(t *testing.T, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, "http://example.com"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://example.com")
	r.Header.Set("Sec-Fetch-Site", "same-origin") // as Kit & Bard's own pages send
	for _, cookie := range cookies {
		if cookie != nil {
			r.AddCookie(cookie)
		}
	}
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	return w
}

func responseObject(t *testing.T, w *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

func cookieFrom(t *testing.T, w *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("missing cookie %s", name)
	return nil
}

func beginOAuth(t *testing.T, f *accountFixture, session *http.Cookie) (string, *http.Cookie) {
	t.Helper()
	state, binding, _ := beginAppOAuth(t, f, `{}`, session)
	return state, binding
}

// beginAppOAuth starts a sign-in with a connect body and returns its authorize URL too.
func beginAppOAuth(t *testing.T, f *accountFixture, body string, session *http.Cookie) (string, *http.Cookie, *url.URL) {
	t.Helper()
	w := f.request(t, "POST", "/api/v1/yoto/connect", body, session)
	if w.Code != 200 {
		t.Fatalf("connect: %d %s", w.Code, w.Body)
	}
	var raw string
	if err := json.Unmarshal(responseObject(t, w)["url"], &raw); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("code_challenge_method") != "S256" {
		t.Fatal("PKCE missing")
	}
	return u.Query().Get("state"), cookieFrom(t, w, "kb-oauth"), u
}

func TestStudioSignInUsesStudioAppAndGrantOnly(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	state, binding, u := beginAppOAuth(t, f, `{"app":"studio"}`, nil)
	if u.Query().Get("client_id") != "studio-client" || u.Query().Get("scope") != yoto.ScopesStudio {
		t.Fatalf("Studio authorize URL asks for %q with %q", u.Query().Get("client_id"), u.Query().Get("scope"))
	}
	callback := "/yoto/callback?code=secret-code&state=" + url.QueryEscape(state)
	if ok := f.request(t, "GET", callback, "", binding); ok.Header().Get("Location") != "/?account=connected" {
		t.Fatal("Studio callback failed")
	}
	if f.exchanged.Load() != "studio-client" {
		t.Fatalf("code exchanged with %v", f.exchanged.Load())
	}
	status := f.request(t, "GET", "/api/v1/yoto/account", "")
	if obj := responseObject(t, status); string(obj["studio"]) != `"ok"` || string(obj["status"]) != `"not_linked"` {
		t.Fatalf("account status after Studio sign-in: %s", status.Body)
	}
	if _, _, u := beginAppOAuth(t, f, `{"app":"players"}`, nil); u.Query().Get("client_id") != "self-hoster-client" || u.Query().Get("scope") != yoto.ScopesPlayers {
		t.Fatal("Players authorize URL changed")
	}
	if w := f.request(t, "POST", "/api/v1/yoto/connect", `{"app":"game"}`, nil); w.Code != 400 {
		t.Fatalf("unknown app: %d", w.Code)
	}
}

func TestOAuthCallbackIsBoundSingleUseAndDoesNotExposeTokens(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	state, binding := beginOAuth(t, f, nil)
	callback := "/yoto/callback?code=secret-code&state=" + url.QueryEscape(state)
	wrong := f.request(t, "GET", callback, "")
	if wrong.Header().Get("Location") != "/?account=failed" || f.calls.Load() != 0 {
		t.Fatal("unbound callback accepted")
	}
	ok := f.request(t, "GET", callback, "", binding)
	if ok.Code != 303 || ok.Header().Get("Location") != "/?account=connected" {
		t.Fatal("callback failed")
	}
	again := f.request(t, "GET", callback, "", binding)
	if again.Header().Get("Location") != "/?account=failed" || f.calls.Load() != 1 {
		t.Fatal("OAuth callback replayed")
	}
	status := f.request(t, "GET", "/api/v1/yoto/account", "")
	if status.Code != 200 || string(responseObject(t, status)["status"]) != `"ok"` {
		t.Fatal("account not connected")
	}
	for _, response := range []*httptest.ResponseRecorder{ok, status} {
		if strings.Contains(response.Body.String(), "private-") {
			t.Error("token exposed in response")
		}
	}
}

func TestPasteBackChecksRegisteredAddressAndState(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	state, binding := beginOAuth(t, f, nil)
	for _, callback := range []string{
		"http://attacker.test/yoto/callback?code=a&state=" + state,
		"http://example.com/yoto/callback?code=a&state=wrong",
	} {
		body, _ := json.Marshal(CallbackRequest{Callback: callback})
		w := f.request(t, "POST", "/api/v1/yoto/complete", string(body), binding)
		if w.Code != 400 || f.calls.Load() != 0 {
			t.Fatal("invalid paste-back reached token endpoint")
		}
	}
	body, _ := json.Marshal(CallbackRequest{Callback: "http://example.com/yoto/callback?code=a&state=" + state})
	w := f.request(t, "POST", "/api/v1/yoto/complete", string(body), binding)
	if w.Code != 200 || f.calls.Load() != 1 {
		t.Fatal("valid paste-back failed")
	}
}

func TestLocalModeRequiresLoginAdminAndServerSideLogout(t *testing.T) {
	f := testAccounts(t, "local", "http://example.com")
	mode := f.request(t, "GET", "/api/v1/setup/status", "")
	if string(responseObject(t, mode)["auth_mode"]) != `"admin"` {
		t.Fatal("legacy local alias did not report administrator mode")
	}
	if w := f.request(t, "GET", "/api/v1/future-private-endpoint", ""); w.Code != 401 {
		t.Fatal("new API paths are not authenticated by default")
	}
	if w := f.request(t, "POST", "/api/v1/yoto/connect", `{}`); w.Code != 401 {
		t.Fatal("anonymous account connection allowed")
	}
	body, _ := json.Marshal(auth.Attempt{Name: "parent", Password: "a long passphrase", SetupCode: f.code})
	w := f.request(t, "POST", "/api/v1/auth/claim", string(body))
	if w.Code != 200 {
		t.Fatalf("claim: %d %s", w.Code, w.Body)
	}
	session := cookieFrom(t, w, "kb-session")
	if !session.HttpOnly || session.SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe session cookie")
	}
	if w := f.request(t, "GET", "/api/v1/auth/me", "", session); w.Code != 200 {
		t.Fatal("session rejected")
	}
	w = f.request(t, "POST", "/api/v1/auth/members", `{}`, session)
	if w.Code != 404 {
		t.Fatal("member management unexpectedly available")
	}
	if w := f.request(t, "POST", "/api/v1/auth/logout", `{}`, session); w.Code != 200 {
		t.Fatal("logout failed")
	}
	if w := f.request(t, "GET", "/api/v1/auth/me", "", session); w.Code != 401 {
		t.Fatal("revoked cookie accepted")
	}
}

func TestSecureCookiesUseConfiguredOriginAndNeverForwardedHeaders(t *testing.T) {
	f := testAccounts(t, "local", "https://example.com")
	body, _ := json.Marshal(auth.Attempt{Name: "parent", Password: "a long passphrase", SetupCode: f.code})
	r := httptest.NewRequestWithContext(t.Context(), "POST", "https://example.com/api/v1/auth/claim", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://example.com")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal("HTTPS claim failed")
	}
	cookie := cookieFrom(t, w, "__Host-kb-session")
	if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.Domain != "" || cookie.MaxAge != 30*24*60*60 {
		t.Fatal("unsafe HTTPS session cookie")
	}
	// A plain-HTTP deployment does not upgrade security assumptions because an
	// untrusted caller supplies X-Forwarded-Proto.
	plain := testAccounts(t, "local", "http://example.com")
	body, _ = json.Marshal(auth.Attempt{Name: "parent", Password: "a long passphrase", SetupCode: plain.code})
	r = httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com/api/v1/auth/claim", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://example.com")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("X-Forwarded-Proto", "https")
	w = httptest.NewRecorder()
	plain.srv.Handler.ServeHTTP(w, r)
	cookie = cookieFrom(t, w, "kb-session")
	if cookie.Secure {
		t.Fatal("forwarded header changed the trusted origin")
	}
}

func TestOAuthExpiredAttemptNeverReachesUpstream(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	state, binding := beginOAuth(t, f, nil)
	// Exercise the same bounded attempt store with an injected clock; no sleeps.
	a := &accountHandlers{opts: AccountOptions{Now: func() time.Time { return time.Unix(1800000000, 0) }}, attempts: make(map[string]authorization)}
	a.attempts[bindingKey(binding.Value)] = authorization{pkce: yoto.PKCE{State: state}, expires: time.Unix(1799999999, 0)}
	r := httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com/yoto/callback", nil)
	r.AddCookie(binding)
	if _, _, err := a.consume(r, state); err == nil {
		t.Fatal("expired attempt accepted")
	}
	if f.calls.Load() != 0 {
		t.Fatal("expired attempt contacted token endpoint")
	}
}
