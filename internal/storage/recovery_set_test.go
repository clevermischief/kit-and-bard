package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func recoverySetFixture(t *testing.T, version int) CutoverRequest {
	t.Helper()
	request := cutoverFixture(t, version)
	for _, name := range []string{"artwork/card.gif", "config-snapshots/player/undo.json", "config-snapshots/player/config.json"} {
		path := filepath.Join(request.DataDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("synthetic private fixture: "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return request
}

func TestRecoverySetStandaloneRestorePreservesFilesAndInvalidatesGrant(t *testing.T) {
	t.Parallel()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	// Include the placeholder catalog through its normal SQLite lifecycle.
	combined, err := Open(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := combined.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	set, err := prepareRecoverySet(t.Context(), request, testRecoverySync)
	if err != nil {
		t.Fatal(err)
	}
	if set.State != "pinned" || len(set.Files) != 6 {
		t.Fatal("incomplete recovery inventory")
	}
	if _, err := activateRecoverableStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	retained := filepath.Join(t.TempDir(), "retained")
	if err := os.Rename(request.DataDir, retained); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(retained, "cutover", "recovery-set")
	if _, err := VerifyRecoverySet(t.Context(), root); err != nil {
		t.Fatal("verification required original paths", err)
	}
	destination := filepath.Join(t.TempDir(), "restored")
	if err := restoreRecoverySet(t.Context(), root, destination, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	assertRecoverySetFilesRestored(t, destination, set)
	assertRestoredGrantSafe(t, destination)
	if err := restoreRecoverySet(t.Context(), root, destination, testRecoverySync); err == nil {
		t.Fatal("restore replaced an existing installation")
	}
	if err := restoreRecoverySet(t.Context(), root, filepath.Join(root, "nested"), testRecoverySync); err == nil {
		t.Fatal("restore wrote into retained evidence")
	}
	if _, err := VerifyRecoverySet(t.Context(), root); err != nil {
		t.Fatal("restore changed recovery evidence", err)
	}
}

func TestRecoverySetActivationRetryPreservesCurrentAccount(t *testing.T) {
	t.Parallel()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	if _, err := activateRecoverableStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Account.BeginRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(request.DataDir, "artwork", "card.gif"), []byte("new active artwork"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(request.DataDir, "cutover", "owners", "account.db")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := activateRecoverableStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("activation retry changed active credentials", err)
	}
}

func TestRecoverySetTamperingBlocksActivationAndRestore(t *testing.T) {
	t.Parallel()
	for _, artifact := range []string{"master.key", "original.db", "artwork/card.gif", "checkpoint.json", "recovery-set.json", "unexpected"} {
		t.Run(artifact, func(t *testing.T) {
			t.Parallel()
			testRecoverySetTampering(t, artifact)
		})
	}
}

func TestRecoverySetEveryPreparationBoundaryResumes(t *testing.T) {
	t.Parallel()
	baseline := recoverySetFixture(t, 14)
	boundaries := 0
	if _, err := prepareRecoverySet(t.Context(), baseline, func(ctx context.Context, root string) error {
		boundaries++
		return testRecoverySync(ctx, root)
	}); err != nil {
		t.Fatal(err)
	}
	for failAt := 1; failAt <= boundaries; failAt++ {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			t.Parallel()
			request := recoverySetFixture(t, 14)
			calls := 0
			failure := errors.New("injected recovery publication failure")
			_, err := prepareRecoverySet(t.Context(), request, func(ctx context.Context, root string) error {
				calls++
				if calls == failAt {
					return failure
				}
				return testRecoverySync(ctx, root)
			})
			if !errors.Is(err, failure) {
				t.Fatal("uncertain publication reported success", err)
			}
			if _, err := prepareRecoverySet(t.Context(), request, testRecoverySync); err != nil {
				t.Fatal("preparation failed to resume", err)
			}
			if _, err := Open(t.Context(), request.DataDir); !errors.Is(err, ErrSeparatedLayout) {
				t.Fatal("incomplete cutover allowed combined startup", err)
			}
		})
	}
}

func TestRecoverySetEveryRestoreBoundaryFailsSafe(t *testing.T) {
	t.Parallel()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	if _, err := prepareRecoverySet(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(request.DataDir, "cutover", "recovery-set")
	boundaries := 0
	if err := restoreRecoverySet(t.Context(), root, filepath.Join(t.TempDir(), "baseline"), func(ctx context.Context, dir string) error {
		boundaries++
		return testRecoverySync(ctx, dir)
	}); err != nil {
		t.Fatal(err)
	}
	for failAt := 1; failAt <= boundaries; failAt++ {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			testRecoverySetRestoreBoundary(t, root, failAt)
		})
	}
}

func assertRecoverySetFilesRestored(t *testing.T, destination string, set RecoverySet) {
	t.Helper()
	for _, entry := range set.Files {
		if entry.Path == "original.db" {
			continue
		}
		if err := matchRecoverySetFile(t.Context(), filepath.Join(destination, filepath.FromSlash(entry.Path)), entry); err != nil {
			t.Fatal("lost recovery file", entry.Path, err)
		}
	}
}

func testRecoverySetTampering(t *testing.T, artifact string) {
	t.Helper()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	if _, err := prepareRecoverySet(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(request.DataDir, "cutover", "recovery-set")
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(artifact)), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := activateRecoverableStores(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("activated with damaged recovery set")
	}
	destination := filepath.Join(t.TempDir(), "absent")
	if err := restoreRecoverySet(t.Context(), root, destination, testRecoverySync); err == nil {
		t.Fatal("restored damaged evidence")
	}
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid evidence created destination")
	}
	if _, err := os.Lstat(filepath.Join(request.DataDir, "active-layout.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid evidence published active layout")
	}
}

func testRecoverySetRestoreBoundary(t *testing.T, root string, failAt int) {
	t.Helper()
	calls := 0
	destination := filepath.Join(t.TempDir(), "failed")
	failure := errors.New("injected restore publication failure")
	err := restoreRecoverySet(t.Context(), root, destination, func(ctx context.Context, dir string) error {
		calls++
		if calls == failAt {
			return failure
		}
		return testRecoverySync(ctx, dir)
	})
	if !errors.Is(err, failure) {
		t.Fatal("uncertain restore reported success", err)
	}
	if _, err := os.Stat(filepath.Join(destination, "tenants", "default.db")); err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(destination, "restore-in-progress")); err == nil {
		if _, err := Open(t.Context(), destination); !errors.Is(err, ErrSeparatedLayout) {
			t.Fatal("interrupted restore allowed runtime", err)
		}
	} else {
		assertRestoredGrantSafe(t, destination)
	}
}

func TestRecoverySetRefusesChangedLiveFilesBeforeActivation(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"artwork/card.gif", "artwork/new.gif"} {
		t.Run(name, func(t *testing.T) {
			testRecoverySetLiveDrift(t, name)
		})
	}
}

func TestRecoverySetRejectsUnsafeInventoryPaths(t *testing.T) {
	t.Parallel()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	set, err := prepareRecoverySet(t.Context(), request, testRecoverySync)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../escape", "/absolute", "artwork/../../escape", "artwork/./file", "artwork\\escape", "C:/escape", "original.db/child"} {
		changed := set
		changed.Files = append([]recoverySetFile(nil), set.Files...)
		changed.Files[2].Path = name
		if err := validateRecoverySet(changed); err == nil {
			t.Fatal("accepted unsafe path", name)
		}
	}
}

func testRecoverySetLiveDrift(t *testing.T, name string) {
	t.Helper()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	if _, err := prepareRecoverySet(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(request.DataDir, filepath.FromSlash(name)), []byte("unexpected writer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := activateRecoverableStores(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("activated after frozen filesystem drift")
	}
	if _, err := os.Lstat(filepath.Join(request.DataDir, "active-layout.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("drift published authority")
	}
	if _, err := VerifyRecoverySet(t.Context(), filepath.Join(request.DataDir, "cutover", "recovery-set")); err != nil {
		t.Fatal("live drift changed retained set", err)
	}
}

func TestRecoverySetRejectsSymlinkTreesAndRetainedFiles(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("symlink acceptance on supported cutover platform")
	}
	for _, pinned := range []bool{false, true} {
		t.Run(fmt.Sprint(pinned), func(t *testing.T) { testRecoverySetSymlink(t, pinned) })
	}
}

func testRecoverySetSymlink(t *testing.T, pinned bool) {
	t.Helper()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	root := request.DataDir
	if pinned {
		if _, err := prepareRecoverySet(t.Context(), request, testRecoverySync); err != nil {
			t.Fatal(err)
		}
		root = filepath.Join(root, "cutover", "recovery-set")
	}
	target := filepath.Join(root, "artwork", "card.gif")
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(request.MasterKeyFile, target); err != nil {
		t.Fatal(err)
	}
	if pinned {
		if _, err := VerifyRecoverySet(t.Context(), root); err == nil {
			t.Fatal("retained symlink accepted")
		}
		return
	}
	if _, err := prepareRecoverySet(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("source symlink copied")
	}
}
