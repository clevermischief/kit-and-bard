package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
	"kitandbard/internal/yoto"
)

func TestFreshStudioOpensFoundationLibraryAndAccount(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	r, err := OpenRuntimeModules(t.Context(), root, modules.Studio)
	if err != nil {
		t.Fatal(err)
	}
	if r.Account == nil || r.Players != nil || !r.Separated() {
		t.Fatal("Studio constructed private Players capabilities or lacks its grant store")
	}
	if studio, err := r.Account.Grant(GrantStudio).Account(t.Context()); err != nil || studio.Status != "not_linked" {
		t.Fatal("fresh Studio grant", studio.Status, err)
	}
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if cards, err := r.Library.StudioMetadata(t.Context()); err != nil || len(cards) != 0 {
		t.Fatal(err)
	}
	for _, db := range []*database{r.Foundation.tenant, r.Library.tenant, r.Account.tenant} {
		assertPoolPragmas(t, db.write)
		assertPoolPragmas(t, db.read)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertNoPlayerArtifacts(t, root)
}

func assertNoPlayerArtifacts(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{"players.db", "master.key", "catalog.db", "tenants", "config-snapshots"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("Studio created disabled artifact", name, err)
		}
	}
}

func TestStudioCombinedUpgradeRefusedWithoutAnyWrites(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	legacy, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "tenants", "default.db")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRuntimeModules(t.Context(), root, modules.Studio); !errors.Is(err, ErrModuleUpgrade) {
		t.Fatal("combined source implicitly upgraded", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("refusal changed combined store", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "local-layout.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("refusal created parallel layout")
	}
}

func TestLocalModuleDisableReenablePreservesPrivateState(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	r, err := OpenRuntimeModules(t.Context(), root, modules.Studio)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Library.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 1, Cards: []yoto.LibraryCard{{ID: "A", Title: "Local metadata", Kind: "myo"}}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	r, err = OpenRuntimeModules(t.Context(), root, modules.Both)
	if err != nil {
		t.Fatal(err)
	}
	if r.RequiresExistingKey() {
		t.Fatal("never-linked local grant requires nonexistent key")
	}
	if err := r.Players.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertDisabledPlayerFilesUntouched(t, root)
	r, err = OpenRuntimeModules(t.Context(), root, modules.Players)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(context.Background()) }()
	collection, err := r.Players.LoadPlayers(t.Context())
	if err != nil || len(collection.Players) != 1 || collection.Players[0].ID != "a" {
		t.Fatal("re-enable lost player state", err)
	}
	cards, err := r.Library.StudioMetadata(t.Context())
	if err != nil || len(cards) != 1 || cards[0].Title != "Local metadata" {
		t.Fatal("module change lost metadata", err)
	}
}

func assertDisabledPlayerFilesUntouched(t *testing.T, root string) {
	t.Helper()
	playerPath := filepath.Join(root, "players.db")
	retained := playerPath + ".retained"
	if err := os.Rename(playerPath, retained); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(playerPath, 0o700); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRuntimeModules(t.Context(), root, modules.Studio)
	if err != nil {
		t.Fatal("disabled Players file was inspected/opened", err)
	}
	if err := r.Check(t.Context()); err != nil {
		t.Fatal("readiness inspected disabled store", err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(playerPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(retained, playerPath); err != nil {
		t.Fatal(err)
	}
}

func TestActivatedStudioSkipsMissingPlayersTarget(t *testing.T) {
	t.Parallel()
	request, r := activatedRuntimeFixture(t)
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(request.DataDir, "cutover", "owners", "players.db")); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRuntimeModules(t.Context(), request.DataDir, modules.Studio)
	if err != nil {
		t.Fatal("Studio inspected the disabled Players owner", err)
	}
	if r.Account == nil || r.Players != nil {
		t.Fatal("Studio needs its grant store and no Players store")
	}
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenRuntimeModules(t.Context(), request.DataDir, modules.Both); err == nil {
		t.Fatal("re-enable recreated missing active grant")
	}
}

func TestLocalInterruptedInitializationAdoptsReadyDataWithoutReset(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	r, err := OpenRuntimeModules(t.Context(), root, modules.Studio)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Library.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 1, Cards: []yoto.LibraryCard{{ID: "A", Title: "Survives interruption", Kind: "myo"}}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	layout, err := readLocalLayout(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	layout.Owners["library"] = "initializing"
	if err := writeCutoverJSON(t.Context(), root, "local-layout.json", layout, syncLocalDirectory); err != nil {
		t.Fatal(err)
	}
	r, err = OpenRuntimeModules(t.Context(), root, modules.Studio)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(context.Background()) }()
	cards, err := r.Library.StudioMetadata(t.Context())
	if err != nil || len(cards) != 1 {
		t.Fatal("interrupted checkpoint reset ready data", err)
	}
	raw, err := r.Exports().ExportSnapshot(t.Context(), []string{"shared.library"}, exportClock)
	if err != nil {
		t.Fatal(err)
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(raw.Sections["shared.library"], &entries); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Exports().ExportSnapshot(t.Context(), []string{"players.history"}, exportClock); err == nil {
		t.Fatal("Studio exported unavailable owner")
	}
}

func TestLocalStartupRefusesConflictingRecoveryArtifacts(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"restore-in-progress", "restore-in-progress.tmp", "preparation.json", "recovery.json", "active-layout.json.tmp"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			r, err := OpenRuntimeModules(t.Context(), root, modules.Studio)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Close(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, name), []byte("blocked"), 0o600); err != nil {
				t.Fatal(err)
			}
			if reopened, err := OpenRuntimeModules(t.Context(), root, modules.Studio); err == nil {
				_ = reopened.Close(t.Context())
				t.Fatal("local inventory bypassed recovery/layout blockade")
			}
		})
	}
}
