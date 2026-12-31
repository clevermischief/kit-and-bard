package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCutoverEveryDurableBoundaryResumes(t *testing.T) {
	t.Parallel()
	baseline := cutoverFixture(t, 14)
	boundaries := 0
	if _, err := activateOwnerStores(t.Context(), baseline, func(ctx context.Context, root string) error {
		boundaries++
		return testRecoverySync(ctx, root)
	}); err != nil {
		t.Fatal(err)
	}
	if boundaries < 10 {
		t.Fatal("missing durable cutover checkpoints")
	}
	for failAt := 1; failAt <= boundaries; failAt++ {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			t.Parallel()
			testCutoverBoundary(t, failAt)
		})
	}
}

func testCutoverBoundary(t *testing.T, failAt int) {
	t.Helper()
	request := cutoverFixture(t, 14)
	failed := errors.New("injected directory sync failure")
	calls := 0
	_, err := activateOwnerStores(t.Context(), request, func(ctx context.Context, root string) error {
		calls++
		if calls == failAt {
			return failed
		}
		return testRecoverySync(ctx, root)
	})
	if !errors.Is(err, failed) {
		t.Fatal("uncertain durability reported success", err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal("restart did not recover", err)
	}
	if _, err := Open(t.Context(), request.DataDir); !errors.Is(err, ErrSeparatedLayout) {
		t.Fatal("restart fell back to combined source", err)
	}
}

func TestCutoverRefusesDriftAndMissingActiveTargets(t *testing.T) {
	t.Parallel()
	for _, artifact := range []string{"original.db", "source.db", "owners/account.db"} {
		t.Run(artifact, func(t *testing.T) {
			t.Parallel()
			testCutoverDrift(t, artifact)
		})
	}
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(request.DataDir, "cutover", "owners", "account.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("missing active credential store was recreated")
	}
}

func testCutoverDrift(t *testing.T, artifact string) {
	t.Helper()
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := freezeCombinedStore(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if artifact == "owners/account.db" {
		if _, err := PrepareOwnerStores(t.Context(), filepath.Join(request.DataDir, "cutover", "source.db"), filepath.Join(request.DataDir, "cutover", "owners")); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(request.DataDir, "cutover", filepath.FromSlash(artifact))
	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("changed cutover artifact accepted")
	}
	if _, err := os.Lstat(filepath.Join(request.DataDir, "active-layout.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed verification activated layout")
	}
}

func TestCutoverCancelChangedKeyAndMalformedManifest(t *testing.T) {
	t.Parallel()
	request := cutoverFixture(t, declaredSchema("tenant"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := activateOwnerStores(ctx, request, testRecoverySync); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(request.DataDir, "cutover")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("canceled cutover created state")
	}
	if _, err := freezeCombinedStore(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(request.MasterKeyFile, make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("changed key binding accepted")
	}
	if err := os.WriteFile(filepath.Join(request.DataDir, "active-layout.json"), []byte(`{"version":999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("malformed active manifest ignored")
	}
}

func TestCutoverAbandonPreservesSourceAndRecovery(t *testing.T) {
	t.Parallel()
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := freezeCombinedStore(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	retained := filepath.Join(request.DataDir, "retained-upgrade")
	if err := os.WriteFile(filepath.Join(request.DataDir, "active-layout.json.tmp"), []byte("interrupted"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := abandonCutover(t.Context(), request.DataDir, retained, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(retained, "original.db")); err != nil {
		t.Fatal("abandon discarded recovery material", err)
	}
	store, err := Open(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal("abandon prevented combined startup", err)
	}
	if err := store.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestCutoverRejectsInitiallyUnboundKey(t *testing.T) {
	t.Parallel()
	request := cutoverFixture(t, declaredSchema("tenant"))
	if err := os.WriteFile(request.MasterKeyFile, make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("activation authenticated ciphertext with an unrelated supplied key")
	}
	if _, err := os.Stat(filepath.Join(request.DataDir, "active-layout.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unbound key activated credential")
	}
}
