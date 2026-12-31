package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"kitandbard/internal/auth"
)

func TestStreamRechecksRevokedSessionInsteadOfCachedPrincipal(t *testing.T) {
	f := testAccounts(t, "admin", "http://example.com")
	body, err := json.Marshal(auth.Attempt{Name: "parent", Password: "a long passphrase", SetupCode: f.code})
	if err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "POST", "/api/v1/auth/claim", string(body))
	if w.Code != 200 {
		t.Fatal("could not create isolated administrator fixture")
	}
	cookie := cookieFrom(t, w, "kb-session")
	principal, err := f.local.Identify(t.Context(), cookie.Value)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(t.Context(), identityKey{}, principal)
	req := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/events", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(cookie)
	a := &accountHandlers{opts: AccountOptions{AuthMode: "admin", Local: f.local}}
	if !a.streamAuthorized(req) {
		t.Fatal("valid administrator rejected")
	}
	if w := f.request(t, "POST", "/api/v1/auth/logout", `{}`, cookie); w.Code != 200 {
		t.Fatal("could not revoke fixture session")
	}
	if a.streamAuthorized(req) {
		t.Fatal("cached principal bypassed stream revocation")
	}
}

func TestHTTPShutdownDrainsIdlePlayerStream(t *testing.T) {
	b := testEvents(t)
	f := testAccounts(t, "none", "http://example.com", b)
	b.Publish(PlayerList{Status: "not_linked", Players: []PlayerView{}})
	srv := httptest.NewUnstartedServer(f.srv.Handler)
	srv.Config.RegisterOnShutdown(b.Close)
	srv.Start()
	defer func() { b.Close(); srv.Close() }()
	response, scanner := openEvents(t, srv, "")
	defer func() { _ = response.Body.Close() }()
	readEvent(t, scanner)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- srv.Config.Shutdown(ctx) }()
	if event := readEvent(t, scanner); event.kind != "server-restarting" {
		t.Fatal("HTTP shutdown did not release idle stream")
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
