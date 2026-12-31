package vault

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestLateRejectedAccessCannotRevokeNewAuthorization(t *testing.T) {
	now := time.Unix(1800000000, 0)
	_, opts := vaultFixture(t, refreshFunc(func(context.Context, time.Time, string) (yoto.Token, error) {
		t.Fatal("401 handling refreshed a credential")
		return yoto.Token{}, nil
	}))
	v, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Put(t.Context(), now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	newPair := yoto.Token{AccessToken: "new-access", RefreshToken: "new-refresh", Expiry: now.Add(time.Hour)}
	if err := v.Put(t.Context(), now, newPair); err != nil {
		t.Fatal(err)
	}
	if err := v.RejectAccess(t.Context(), "initial-access-secret", 1); err != nil {
		t.Fatal(err)
	}
	pair, err := v.Access(t.Context(), now)
	if err != nil || pair.AccessToken != "new-access" {
		t.Fatal("late API rejection revoked new sign-in")
	}
	// Even identical access-token bytes must not let an earlier login's 401
	// revoke a later explicit authorization.
	if err := v.Put(t.Context(), now, newPair); err != nil {
		t.Fatal(err)
	}
	if err := v.RejectAccess(t.Context(), "new-access", 2); err != nil {
		t.Fatal(err)
	}
	if status, err := v.Inspect(t.Context()); err != nil || status != "ok" {
		t.Fatal("old authorization rejected a newer identical access token")
	}
	if err := v.RejectAccess(t.Context(), "new-access", v.AuthorizationVersion()); err != nil {
		t.Fatal(err)
	}
	status, err := v.Inspect(t.Context())
	if err != nil || status != "needs_sign_in" {
		t.Fatal("rejected current access did not require sign-in")
	}
	if _, err := v.Access(t.Context(), now); !errors.Is(err, yoto.ErrSignInRequired) {
		t.Fatal("rejected access remained cached")
	}
}
