package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/library"
	"kitandbard/internal/storage/tenantdb"
	"kitandbard/internal/yoto"
)

func activatedRuntimeFixture(t *testing.T) (CutoverRequest, *Runtime) {
	t.Helper()
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	return request, r
}

func TestRuntimeFreshCombinedPreservesBehavior(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	r, err := OpenRuntime(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if r.Separated() || r.Foundation != r.Account || r.Library != r.Players {
		t.Fatal("combined aliases changed")
	}
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertCombinedLibraryUsage(t, r)
	exported, err := r.Exports().ExportSnapshot(t.Context(), []string{"shared.library"}, exportClock)
	if err != nil || len(exported.OwnerSnapshots) != 0 || exported.Consistency == instanceexport.OwnerConsistency {
		t.Fatal("combined export contract changed", err)
	}
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := r.Check(t.Context()); err == nil {
		t.Fatal("closed runtime ready")
	}
	if _, err := os.Lstat(filepath.Join(root, "active-layout.json")); !os.IsNotExist(err) {
		t.Fatal("startup silently activated owner stores")
	}
}

func assertCombinedLibraryUsage(t *testing.T, r *Runtime) {
	t.Helper()
	card := yoto.LibraryCard{ID: "A", Title: "Story", Kind: "myo", PlayedAt: batteryValue(int64(1234))}
	if err := r.PlayerLibrary().SaveLibrary(t.Context(), library.Snapshot{Cards: []yoto.LibraryCard{card}, SyncedAt: 100}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := r.PlayerLibrary().LoadLibrary(t.Context())
	if err != nil || len(snapshot.Cards) != 1 || snapshot.Cards[0].PlayedAt == nil || *snapshot.Cards[0].PlayedAt != 1234 {
		t.Fatal("combined usage lost", err)
	}
}

func TestRuntimeActiveOwnersIgnoreRetainedCombinedFiles(t *testing.T) {
	t.Parallel()
	request, r := activatedRuntimeFixture(t)
	if !r.Separated() || r.Foundation == r.Account || r.Library == r.Players {
		t.Fatal("owners share pools")
	}
	for _, path := range []string{filepath.Join(request.DataDir, "catalog.db"), filepath.Join(request.DataDir, "tenants", "default.db")} {
		if err := os.WriteFile(path, []byte("retained-combined-must-never-open"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertRuntimeFoundation(t, r)
	assertRuntimeExports(t, r)
	if err := r.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal("restart inspected retained combined files", err)
	}
	if err := reopened.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func assertRuntimeFoundation(t *testing.T, r *Runtime) {
	t.Helper()
	user, err := r.Foundation.UserByName(t.Context(), "account-private-name")
	if err != nil || user.ID != 1 || user.PasswordHash != "password-private-secret" {
		t.Fatal("foundation data lost", err)
	}
	if err := r.Foundation.CreateSession(t.Context(), tenantdb.CreateSessionParams{IDSha256: "new-session", UserID: user.ID, CreatedAt: 1000, ExpiresAt: 9000}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Foundation.FindSession(t.Context(), tenantdb.FindSessionParams{IDSha256: "new-session", ExpiresAt: 2000}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Library.Account(t.Context()); err == nil {
		t.Fatal("library contains account state")
	}
	if _, err := r.Foundation.LoadPlayers(t.Context()); err == nil {
		t.Fatal("foundation contains Players state")
	}
	if _, _, err := r.Account.Setting(t.Context(), "diagnostics"); err == nil {
		t.Fatal("vault contains feature settings")
	}
}

func assertRuntimeExports(t *testing.T, r *Runtime) {
	t.Helper()
	raw, err := instanceexport.New(r.Exports(), exportClock, "runtime-test").Export(t.Context(), instanceexport.Selection{Scope: "combined", Sections: allExportSections()})
	if err != nil {
		t.Fatal(err)
	}
	var bundle instanceexport.Bundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.Manifest.Consistency != instanceexport.OwnerConsistency || len(bundle.Manifest.OwnerSnapshots) != 2 {
		t.Fatal("owner export boundaries missing")
	}
	assertExportManifest(t, bundle)
	assertExportReferences(t, bundle)
}
