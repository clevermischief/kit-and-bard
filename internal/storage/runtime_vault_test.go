package storage

import (
	"bytes"
	"context"
	"testing"
	"time"

	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

func runtimeVaultOptions(t *testing.T, r *Runtime, refresh *preparationRefresher) vault.Options {
	t.Helper()
	return vault.Options{Repository: r.Account, OAuth: refresh, Key: bytes.Repeat([]byte{0x5a}, 32),
		Random: bytes.NewReader(make([]byte, 24)), ClientID: "test-client", Redirect: "https://example.test/yoto/callback"}
}

func TestRuntimeVaultPendingRefreshRequiresSignInOnlyInActiveStore(t *testing.T) {
	t.Parallel()
	request := cutoverFixture(t, declaredSchema("tenant"))
	db, err := openDatabase(t.Context(), request.DataDir+"/tenants/default.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := (&Store{tenant: db}).BeginRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := db.close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(context.Background()) }()
	refresh := &preparationRefresher{}
	grant, err := vault.New(t.Context(), runtimeVaultOptions(t, r, refresh))
	if err != nil {
		t.Fatal(err)
	}
	if status, err := grant.Status(t.Context()); err != nil || status != "needs_sign_in" {
		t.Fatal("uncertain active grant accepted", err)
	}
	if _, err := grant.Access(t.Context(), exportClock()); err == nil || refresh.calls != 0 {
		t.Fatal("uncertain token reached provider")
	}
	// Opening the archived source for immutable inspection is only test evidence;
	// the runtime never reads, resets or replays its still-pending credential.
	original, err := openImmutableDatabase(t.Context(), request.DataDir+"/cutover/original.db", declaredSchema("tenant"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = original.Close() }()
	var marker int
	if err := original.QueryRowContext(t.Context(), testSQL(t, "runtime_pending.sql")).Scan(&marker); err != nil || marker != 1 {
		t.Fatal("runtime changed retained credential", err)
	}
}

func TestRuntimeVaultNewGrantSurvivesShutdownAndRestart(t *testing.T) {
	t.Parallel()
	request, r := activatedRuntimeFixture(t)
	refresh := &preparationRefresher{}
	grant, err := vault.New(t.Context(), runtimeVaultOptions(t, r, refresh))
	if err != nil {
		t.Fatal(err)
	}
	if err := grant.Put(t.Context(), exportClock(), yoto.Token{AccessToken: "new-access", RefreshToken: "new-refresh", Expiry: exportClock().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	newRecord, err := r.Account.Account(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	restarted, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restarted.Close(context.Background()) }()
	retained, err := restarted.Account.Account(t.Context())
	if err != nil || !bytes.Equal(retained.RefreshCipher, newRecord.RefreshCipher) || retained.RefreshInProgress != 0 {
		t.Fatal("restart replaced active grant with frozen source", err)
	}
	if _, err := vault.New(t.Context(), runtimeVaultOptions(t, restarted, refresh)); err != nil || refresh.calls != 0 {
		t.Fatal("restart refreshed provider", err)
	}
}
