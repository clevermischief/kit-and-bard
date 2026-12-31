package vault

import (
	"context"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestInspectNeverRefreshesAndDoesNotWaitForAnActiveRefresh(t *testing.T) {
	var calls int
	store, opts := vaultFixture(t, func(context.Context, time.Time, string) (yoto.Token, error) {
		calls++
		return yoto.Token{}, yoto.ErrSignInRequired
	})
	v, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := v.Inspect(t.Context()); err != nil || status != "not_linked" {
		t.Fatal("new instance not inspectable")
	}
	now := time.Unix(1800000000, 0)
	if err := v.Put(t.Context(), now, initialPair(now)); err != nil {
		t.Fatal(err)
	}
	if err := store.BeginRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	v.lock <- struct{}{} // A real refresh owns this lock across its network call.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	status, inspectErr := v.Inspect(ctx)
	cancel()
	<-v.lock
	if inspectErr != nil || status != "refreshing" {
		t.Fatalf("inspection waited for refresh: %v", inspectErr)
	}
	state, err := store.Account(t.Context())
	if err != nil || state.RefreshInProgress != 1 || calls != 0 {
		t.Fatal("inspection changed or refreshed the account")
	}
	if err := store.RequireSignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	if status, err := v.Inspect(t.Context()); err != nil || status != "needs_sign_in" {
		t.Fatal("sign-in state made instance unready")
	}
}
