package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kitandbard/internal/modules"
)

func openStudioRuntime(t *testing.T, root string, enabled modules.Selection) *Runtime {
	t.Helper()
	r, err := OpenRuntimeModules(t.Context(), root, enabled)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	return r
}

func assertStudioStore(t *testing.T, r *Runtime, root string) {
	t.Helper()
	if r.Studio == nil {
		t.Fatal("Studio enabled without its store")
	}
	if n, err := r.Studio.StudioDraftCount(t.Context()); err != nil || n != 0 {
		t.Fatal("Studio store", n, err)
	}
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "studio.db")); err != nil {
		t.Fatal("studio.db not at the data root", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "studio.db.tmp")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temporary Studio store left behind", err)
	}
}

func TestStudioStoreBesideEveryLayout(t *testing.T) {
	t.Parallel()
	t.Run("fresh Studio-only", func(t *testing.T) {
		root := t.TempDir()
		assertStudioStore(t, openStudioRuntime(t, root, modules.Studio), root)
	})
	t.Run("combined", func(t *testing.T) {
		root := t.TempDir()
		r := openStudioRuntime(t, root, modules.Both)
		if r.Separated() {
			t.Fatal("fresh combined default changed layout")
		}
		assertStudioStore(t, r, root)
		if err := r.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
		assertStudioStore(t, openStudioRuntime(t, root, modules.Both), root) // reopened, not rebuilt
	})
	t.Run("activated", func(t *testing.T) {
		request, r := activatedRuntimeFixture(t)
		if err := r.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
		assertStudioStore(t, openStudioRuntime(t, request.DataDir, modules.Both), request.DataDir)
	})
}

func TestPlayersOnlyCreatesNoStudioStore(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if r := openStudioRuntime(t, root, modules.Players); r.Studio != nil {
		t.Fatal("Players-only opened Studio")
	}
	if _, err := os.Lstat(filepath.Join(root, "studio.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Players-only created studio.db", err)
	}
}

func TestStudioStoreDiscardsUnpublishedTemporaryFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, suffix := range []string{"", "-wal", "-journal"} {
		if err := os.WriteFile(filepath.Join(root, "studio.db.tmp"+suffix), []byte("interrupted"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := openStudioRuntime(t, root, modules.Studio)
	assertStudioStore(t, r, root)
	for _, suffix := range []string{"-wal", "-journal"} {
		if _, err := os.Lstat(filepath.Join(root, "studio.db.tmp"+suffix)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("temporary side file kept", suffix)
		}
	}
}

func TestDamagedStudioStoreRefusesStartupWithoutReplacingIt(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "studio.db")
	if err := os.WriteFile(path, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, err := OpenRuntimeModules(t.Context(), root, modules.Studio); err == nil {
		_ = r.Close(t.Context())
		t.Fatal("damaged Studio store accepted")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, []byte("not a database")) {
		t.Fatal("damaged Studio store replaced", err)
	}
}
