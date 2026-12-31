package yoto

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRevokeSendsOnlyClientIDAndToken(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/oauth/revoke" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Errorf("content type %q", ct)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		got = r.PostForm
	}))
	defer srv.Close()
	o := OAuth{HTTP: srv.Client(), ClientID: "client-1", LoginBase: srv.URL}
	if err := o.Revoke(context.Background(), "rt-secret"); err != nil {
		t.Fatal(err)
	}
	want := url.Values{"client_id": {"client-1"}, "token": {"rt-secret"}, "token_type_hint": {"refresh_token"}}
	if got.Encode() != want.Encode() {
		t.Fatalf("form %v, want %v", got, want)
	}
}

func TestRevokeRefusalKeepsOnlyTheErrorCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"rt-secret was not issued to you"}`))
	}))
	defer srv.Close()
	o := OAuth{HTTP: srv.Client(), ClientID: "client-1", LoginBase: srv.URL}
	err := o.Revoke(context.Background(), "rt-secret")
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Status != http.StatusUnauthorized || oe.Code != "invalid_client" {
		t.Fatalf("err %v", err)
	}
	if strings.Contains(err.Error(), "rt-secret") {
		t.Fatalf("error leaks the token: %v", err)
	}
}

func TestRevokeWithoutTokenSendsNothing(t *testing.T) {
	o := OAuth{HTTP: &http.Client{Transport: failTransport{t}}, ClientID: "c", LoginBase: "https://login.invalid"}
	if err := o.Revoke(context.Background(), ""); !errors.Is(err, ErrSignInRequired) {
		t.Fatalf("err %v", err)
	}
}

type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Fatal("no request expected")
	return nil, errors.New("unreachable")
}

func TestSilentAuthorizeURLAsksForNoPrompt(t *testing.T) {
	o := OAuth{ClientID: "c", RedirectURI: "http://127.0.0.1:8765/callback", Scope: ScopesAll, LoginBase: LoginBase}
	u, err := url.Parse(o.SilentAuthorizeURL(PKCE{Challenge: "ch", State: "st"}))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("prompt") != "none" || q.Get("state") != "st" || q.Get("client_id") != "c" || q.Get("code_challenge") != "ch" {
		t.Fatalf("query %v", q)
	}
}
