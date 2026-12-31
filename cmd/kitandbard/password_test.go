package main

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/auth"
	"kitandbard/internal/instancelock"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
	"kitandbard/internal/storage/tenantdb"
)

func resetFixture(t *testing.T, dir string, enabled modules.Selection) (*storage.Runtime, *auth.Service, string) {
	t.Helper()
	r, err := storage.OpenRuntimeModules(t.Context(), dir, enabled)
	if err != nil {
		t.Fatal(err)
	}
	s, code, err := auth.New(t.Context(), auth.Options{Users: r.Foundation, Sessions: r.Foundation, SessionAdmin: r.Foundation, Now: time.Now, Random: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	return r, s, code
}

func TestOfflinePasswordReset(t *testing.T) {
	for label, enabled := range map[string]modules.Selection{"studio": modules.Studio, "players": modules.Players, "players,studio": modules.Both} {
		t.Run(label, func(t *testing.T) { checkOfflinePassword(t, label, enabled) })
	}
}

func checkOfflinePassword(t *testing.T, label string, enabled modules.Selection) {
	t.Helper()
	dir, ctx := t.TempDir(), t.Context()
	env := map[string]string{"DATA_DIR": dir, "APP_MODULES": label, "AUTH_MODE": "admin"}
	reset := func() error {
		return resetPassword(ctx, func(k string) string { return env[k] }, strings.NewReader(" new test password \r\n"))
	}
	if reset() == nil {
		t.Fatal("empty installation was claimed")
	}
	r, s, code := resetFixture(t, dir, enabled)
	old := auth.Attempt{Name: "parent", Password: "old test password", SetupCode: code}
	token, err := s.Login(ctx, old, true)
	if err != nil {
		t.Fatal(err)
	}
	u, err := r.Foundation.LocalAdmin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Account.SaveAccount(ctx, tenantdb.SaveAccountParams{ClientID: "example", RefreshCipher: []byte("fixture")}); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatal(err)
	}
	env["AUTH_MODE"] = "none"
	if reset() == nil {
		t.Fatal("changed credentials in no-login mode")
	}
	env["AUTH_MODE"] = "local"
	lock, err := instancelock.Acquire(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(reset(), instancelock.ErrBusy) {
		t.Error("did not respect instance lock")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := reset(); err != nil {
		t.Fatal(err)
	}
	restored, login, code := resetFixture(t, dir, enabled)
	t.Cleanup(func() { _ = restored.Close(context.Background()) })
	if code != "" {
		t.Fatal("account was erased")
	}
	if _, err := login.Identify(ctx, token); err == nil {
		t.Fatal("previous session works")
	}
	if _, err := login.Login(ctx, old, false); err == nil {
		t.Fatal("old password works")
	}
	if _, err := login.Login(ctx, auth.Attempt{Name: "parent", Password: " new test password "}, false); err != nil {
		t.Fatal(err)
	}
	assertRecoveryState(t, restored, u)
}

func assertRecoveryState(t *testing.T, rt *storage.Runtime, old tenantdb.User) {
	t.Helper()
	ctx := t.Context()
	grant, err := rt.Account.Account(ctx)
	if err != nil || string(grant.RefreshCipher) != "fixture" {
		t.Fatal("recovery changed provider data", err)
	}
	n, err := rt.Foundation.IssueAdminSession(ctx, tenantdb.IssueAdminSessionParams{
		IDSha256: strings.Repeat("c", 64), UserID: old.ID, VerifiedHash: old.PasswordHash, CreatedAt: 1, ExpiresAt: 5000,
	})
	if err != nil || n != 0 {
		t.Fatal("in-flight login with an obsolete password could create a session", n, err)
	}
}

func TestRecoveryInput(t *testing.T) {
	for _, input := range []string{"", "too short", "two passwords\nanother one", strings.Repeat("a", 1025), strings.Repeat("x", 14) + "\xff"} {
		if _, err := readPassword(t.Context(), strings.NewReader(input)); err == nil || input != "" && strings.Contains(err.Error(), input) {
			t.Fatal("invalid input accepted or revealed")
		}
	}
}
