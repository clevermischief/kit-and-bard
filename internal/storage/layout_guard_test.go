package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kitandbard/internal/storage/tenantdb"
)

func TestCombinedOpenRefusesCutoverArtifactsBeforeCreatingAnything(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"active-layout.json", "active-layout.json.tmp", "cutover", "restore-in-progress", "restore-in-progress.tmp", "preparation.json", "recovery.json", "foundation.db", "account.db", "library.db", "players.db"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, name), []byte("incomplete"), 0o600); err != nil {
				t.Fatal(err)
			}
			if store, err := Open(t.Context(), root); !errors.Is(err, ErrSeparatedLayout) || store != nil {
				t.Fatal("combined runtime accepted cutover artifacts", err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 || entries[0].Name() != name {
				t.Fatal("refused opener initialized parallel state", err)
			}
		})
	}
}

func TestCombinedOpenNeverFallsBackToRetainedCredentialAfterActivationMarker(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := openTestStore(t, root)
	if _, err := store.tenant.write.ExecContext(t.Context(), testSQL(t, "instance_export.sql")); err != nil {
		t.Fatal(err)
	}
	before, err := tenantdb.New(store.tenant.read).Account(t.Context(), GrantPlayers)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "active-layout.json"), []byte(`{"missing":"targets"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if reopened, err := Open(t.Context(), root); !errors.Is(err, ErrSeparatedLayout) || reopened != nil {
		t.Fatal("combined credential fallback was possible", err)
	}
	after, err := tenantdb.New(store.tenant.read).Account(t.Context(), GrantPlayers)
	if err != nil || string(before.RefreshCipher) != string(after.RefreshCipher) || before.RefreshInProgress != after.RefreshInProgress {
		t.Fatal("refused opener changed retained credential state", err)
	}
}
