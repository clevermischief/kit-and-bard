package server

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"kitandbard/internal/auth"
)

func TestPasswordChangeEndsAllBrowserSessions(t *testing.T) {
	const path = "/api/v1/auth/password"
	const current = `{"name":"parent","password":"old test passphrase"}`
	const change = `{"current":"old test passphrase","replacement":"new test passphrase"}`
	f := testAccounts(t, "admin", "http://example.com")
	if w := f.request(t, "POST", path, change); w.Code != 401 {
		t.Fatal("anonymous password change", w.Code)
	}
	body, _ := json.Marshal(auth.Attempt{Name: "parent", Password: "old test passphrase", SetupCode: f.code})
	first := cookieFrom(t, f.request(t, "POST", "/api/v1/auth/claim", string(body)), "kb-session")
	second := cookieFrom(t, f.request(t, "POST", "/api/v1/auth/login", current), "kb-session")
	for _, bad := range []string{`{"current":"wrong","replacement":"new test passphrase"}`, `{"current":"old test passphrase","replacement":"short"}`} {
		if w := f.request(t, "POST", path, bad, first); w.Code != 401 {
			t.Errorf("wrong password rejection %d", w.Code)
		}
	}
	checkPasswordSessions(t, f, 200, first, second)
	if w := f.request(t, "POST", path, change, first); w.Code != 200 {
		t.Fatal("signed-in password change", w.Code)
	}
	checkPasswordSessions(t, f, 401, first, second)
	restarted, code, err := auth.New(t.Context(), auth.Options{Users: f.store, Sessions: f.store, SessionAdmin: f.store, Random: rand.Reader, Now: time.Now})
	if err != nil || code != "" {
		t.Fatal("administrator lost", err)
	}
	attempt := auth.Attempt{Name: "parent", Password: "old test passphrase"}
	if _, err := restarted.Login(t.Context(), attempt, false); err == nil {
		t.Fatal("old password still works")
	}
	attempt.Password = "new test passphrase"
	if _, err := restarted.Login(t.Context(), attempt, false); err != nil {
		t.Fatal("new password rejected", err)
	}
}

func checkPasswordSessions(t *testing.T, f *accountFixture, status int, cookies ...*http.Cookie) {
	t.Helper()
	for _, cookie := range cookies {
		if w := f.request(t, "GET", "/api/v1/auth/me", "", cookie); w.Code != status {
			t.Errorf("session status %d want %d", w.Code, status)
		}
	}
}

func TestPasswordChangeUnavailableWithoutLogin(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	if w := f.request(t, "POST", "/api/v1/auth/password", `{}`); w.Code != 404 {
		t.Fatal("no-login mode offered password management", w.Code)
	}
}
