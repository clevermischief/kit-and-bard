package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"kitandbard/internal/storage/tenantdb"
)

func combinedRestoreFixture(t *testing.T) CombinedRecoveryRequest {
	t.Helper()
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	return CombinedRecoveryRequest{CutoverDir: filepath.Join(request.DataDir, "cutover"), MasterKeyFile: request.MasterKeyFile,
		Destination: filepath.Join(t.TempDir(), "restored")}
}

func TestCutoverRestoreAlwaysInvalidatesOldGrant(t *testing.T) {
	t.Parallel()
	request := combinedRestoreFixture(t)
	if err := restoreCombinedRecovery(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	assertRestoredGrantSafe(t, request.Destination)
	// The original retained backup is immutable recovery evidence.
	var report CutoverCheckpoint
	if err := readCutoverJSON(t.Context(), filepath.Join(request.CutoverDir, "checkpoint.json"), &report); err != nil {
		t.Fatal(err)
	}
	if err := verifyOriginalSnapshot(t.Context(), request.CutoverDir, report); err != nil {
		t.Fatal(err)
	}
	if err := restoreCombinedRecovery(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("restore replaced existing destination")
	}
}

func assertRestoredGrantSafe(t *testing.T, root string) {
	t.Helper()
	store, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close(context.Background()) }()
	account, err := tenantdb.New(store.tenant.read).Account(t.Context(), GrantPlayers)
	if err != nil {
		t.Fatal(err)
	}
	if len(account.RefreshCipher) != 0 || account.RefreshInProgress != 0 || account.AccessExpiresAt != 0 || account.Status != "needs_sign_in" {
		t.Fatal("rollback restored usable or uncertain credential")
	}
}

func TestCutoverRestoreEveryDurableBoundaryFailsSafe(t *testing.T) {
	t.Parallel()
	baseline := combinedRestoreFixture(t)
	boundaries := 0
	if err := restoreCombinedRecovery(t.Context(), baseline, func(ctx context.Context, root string) error {
		boundaries++
		return testRecoverySync(ctx, root)
	}); err != nil {
		t.Fatal(err)
	}
	for failAt := 1; failAt <= boundaries; failAt++ {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) { t.Parallel(); testRestoreFailure(t, failAt) })
	}
}

func testRestoreFailure(t *testing.T, failAt int) {
	t.Helper()
	request := combinedRestoreFixture(t)
	calls := 0
	failed := errors.New("injected recovery directory sync failure")
	err := restoreCombinedRecovery(t.Context(), request, func(ctx context.Context, root string) error {
		calls++
		if calls == failAt {
			return failed
		}
		return testRecoverySync(ctx, root)
	})
	if !errors.Is(err, failed) {
		t.Fatal("uncertain recovery reported success", err)
	}
	path := filepath.Join(request.Destination, "tenants", "default.db")
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return
	}
	store, err := Open(t.Context(), request.Destination)
	if errors.Is(err, ErrSeparatedLayout) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertRestoredGrantSafe(t, request.Destination)
}

func TestCutoverRestoreRefusesChangedKeyAndOriginal(t *testing.T) {
	t.Parallel()
	request := combinedRestoreFixture(t)
	if err := os.WriteFile(request.MasterKeyFile, make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := restoreCombinedRecovery(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("restore accepted mismatched master key")
	}
	if _, err := os.Lstat(request.Destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid restore created destination")
	}
}
