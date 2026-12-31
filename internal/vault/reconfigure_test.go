package vault

import (
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestReconfigureInvalidatesActiveGrantWithoutReplay(t *testing.T) {
	ctx := t.Context()
	store, opts := vaultFixture(t, nil)
	now := time.Unix(1_700_000_000, 0)
	v, err := New(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Put(ctx, now, yoto.Token{
		AccessToken:  "access-old",
		RefreshToken: "refresh-old",
		Expiry:       now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	beforeVer := v.AuthorizationVersion()

	// Reconfiguring with the same registration keeps the active grant intact.
	changed, err := v.Reconfigure(ctx, opts.OAuth, opts.ClientID, opts.Redirect)
	if err != nil || changed {
		t.Fatalf("same registration changed=%v err=%v", changed, err)
	}

	// Switching to a new client ID marks needs_sign_in, clears cached access, and refuses refresh.
	changed, err = v.Reconfigure(ctx, opts.OAuth, "new-client", "https://auth.kitandbard.com/callback")
	if err != nil || !changed {
		t.Fatalf("new registration changed=%v err=%v", changed, err)
	}
	if v.AuthorizationVersion() == beforeVer {
		t.Fatal("authorization version did not advance on reconfiguration")
	}
	status, err := v.Status(ctx)
	if err != nil || status != "needs_sign_in" {
		t.Fatalf("status = %q, err = %v", status, err)
	}
	if _, err := v.Access(ctx, now); err != yoto.ErrSignInRequired {
		t.Fatalf("expected ErrSignInRequired after reconfigure, got %v", err)
	}
	// A fresh sign-in commits under the new registration.
	if err := v.Put(ctx, now, yoto.Token{
		AccessToken:  "access-new",
		RefreshToken: "refresh-new",
		Expiry:       now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	state, err := store.Account(ctx)
	if err != nil || state.ClientID != "new-client" || state.RedirectUri != "https://auth.kitandbard.com/callback" {
		t.Fatalf("saved account registration mismatch: %+v %v", state, err)
	}
}
