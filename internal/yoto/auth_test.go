package yoto

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)

func TestNewPKCE(t *testing.T) {
	p, err := NewPKCE(bytes.NewReader(bytes.Repeat([]byte{7}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(p.Verifier))
	if want := base64.RawURLEncoding.EncodeToString(sum[:]); p.Challenge != want {
		t.Errorf("challenge = %s, want S256 of verifier %s", p.Challenge, want)
	}
	if len(p.Verifier) < 43 || p.State == "" {
		t.Errorf("verifier %d chars, state %q", len(p.Verifier), p.State)
	}
	if _, err := NewPKCE(bytes.NewReader(nil)); err == nil {
		t.Error("short random source accepted")
	}
}

func TestAuthorizeURL(t *testing.T) {
	o := OAuth{ClientID: "cid", RedirectURI: "http://127.0.0.1:8765/callback", Scope: ScopesPlayers, LoginBase: LoginBase}
	u, err := url.Parse(o.AuthorizeURL(PKCE{Challenge: "ch", State: "st"}))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "login.yotoplay.com" || u.Path != "/authorize" {
		t.Errorf("url = %s", u)
	}
	for k, want := range map[string]string{
		"client_id": "cid", "code_challenge": "ch", "code_challenge_method": "S256", "state": "st",
		"audience": Audience, "response_type": "code", "redirect_uri": "http://127.0.0.1:8765/callback",
	} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	if q.Get("scope") != ScopesPlayers {
		t.Errorf("scope = %q", q.Get("scope"))
	}
}

// The Studio app must never ask for a device or family scope, or it cannot be verified.
func TestStudioScopesHaveNoDeviceScope(t *testing.T) {
	for _, scope := range strings.Fields(ScopesStudio) {
		if strings.HasPrefix(scope, "family:") {
			t.Errorf("Studio asks for %s", scope)
		}
	}
	for _, scope := range strings.Fields(ScopesPlayers) {
		if strings.HasPrefix(scope, "user:") {
			t.Errorf("Players asks for %s", scope)
		}
	}
	for _, scope := range strings.Fields(ScopesPlayers + " " + ScopesStudio) {
		if !strings.Contains(" "+ScopesAll+" ", " "+scope+" ") {
			t.Errorf("ScopesAll lacks %s", scope)
		}
	}
}

// tokenServer answers /oauth/token with status and body, recording the last form.
func tokenServer(t *testing.T, status int, body string, form *url.Values) OAuth {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		*form = r.PostForm
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return OAuth{HTTP: srv.Client(), ClientID: "cid", RedirectURI: "http://127.0.0.1:8765/callback", LoginBase: srv.URL}
}

func TestExchange(t *testing.T) {
	var form url.Values
	o := tokenServer(t, 200, `{"access_token":"at1","refresh_token":"rt1","expires_in":86400}`, &form)
	tok, err := o.Exchange(context.Background(), testNow, PKCE{Verifier: "ver"}, "code1")
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "at1" || tok.RefreshToken != "rt1" || !tok.Expiry.Equal(testNow.Add(24*time.Hour)) {
		t.Errorf("token = %+v", tok)
	}
	if form.Get("grant_type") != "authorization_code" || form.Get("code_verifier") != "ver" ||
		form.Get("code") != "code1" || form.Get("redirect_uri") != o.RedirectURI {
		t.Errorf("form = %v", form)
	}
}

func TestRefreshKeepsOldTokenWhenNoneReturned(t *testing.T) {
	var form url.Values
	o := tokenServer(t, 200, `{"access_token":"at2","expires_in":60}`, &form)
	tok, err := o.Refresh(context.Background(), testNow, "rt-old")
	if err != nil {
		t.Fatal(err)
	}
	if tok.RefreshToken != "rt-old" || form.Get("refresh_token") != "rt-old" || form.Get("grant_type") != "refresh_token" {
		t.Errorf("token = %+v, form = %v", tok, form)
	}
	if !tok.Valid(testNow, 30*time.Second) || tok.Valid(testNow, 2*time.Minute) {
		t.Error("Valid margin wrong")
	}
}

func TestRefreshErrors(t *testing.T) {
	var form url.Values
	o := tokenServer(t, 403, `{"error":"invalid_grant","error_description":"Unknown or invalid refresh token rt-secret"}`, &form)
	_, err := o.Refresh(context.Background(), testNow, "rt-secret")
	if !errors.Is(err, ErrSignInRequired) {
		t.Errorf("err = %v, want ErrSignInRequired", err)
	}
	if strings.Contains(err.Error(), "rt-secret") {
		t.Errorf("error leaks token: %v", err)
	}
	if _, err := o.Refresh(context.Background(), testNow, ""); !errors.Is(err, ErrSignInRequired) {
		t.Errorf("empty refresh token: %v", err)
	}

	o = tokenServer(t, 500, `<html>oops</html>`, &form)
	_, err = o.Refresh(context.Background(), testNow, "rt")
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Status != 500 || oe.Code != "" || errors.Is(err, ErrSignInRequired) {
		t.Errorf("err = %v", err)
	}
}

func TestTokenLogValueRedacts(t *testing.T) {
	if v := (Token{AccessToken: "secret"}).LogValue().String(); v != "[REDACTED]" {
		t.Errorf("LogValue = %s", v)
	}
}

func TestDevices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"devices":[{"deviceId":"dev-v3-1","name":"Bedroom","online":true,"deviceType":"v3","deviceFamily":"v3"}]}`))
	}))
	defer srv.Close()
	api := API{HTTP: srv.Client(), Base: srv.URL}
	devs, err := api.Devices(context.Background(), "at")
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 || devs[0].DeviceID != "dev-v3-1" || !devs[0].Online || devs[0].DeviceType != "v3" {
		t.Errorf("devices = %+v", devs)
	}
	_, err = api.Devices(context.Background(), "wrong")
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != http.StatusUnauthorized {
		t.Errorf("err = %v", err)
	}
}
