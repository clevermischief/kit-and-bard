package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"kitandbard/internal/storage/tenantdb"
	"kitandbard/internal/vault"
	"kitandbard/internal/yoto"
)

func cutoverFixture(t *testing.T, version int) CutoverRequest {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "tenants"), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := openDatabase(t.Context(), filepath.Join(root, "tenants", "default.db"))
	if err != nil {
		t.Fatal(err)
	}
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps[:version] {
		if err := applyMigration(t.Context(), db.write, step); err != nil {
			t.Fatal(err)
		}
	}
	if version == declaredSchema("tenant") {
		if _, err := db.write.ExecContext(t.Context(), testSQL(t, "instance_export.sql")); err != nil {
			t.Fatal(err)
		}
		seedCutoverGrant(t, db)
	}
	if err := db.close(t.Context()); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(root, "master.key")
	if err := os.WriteFile(key, bytes.Repeat([]byte{0x5a}, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	return CutoverRequest{DataDir: root, MasterKeyFile: key}
}

func seedCutoverGrant(t *testing.T, db *database) {
	t.Helper()
	if err := tenantdb.New(db.write).RequireEverySignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	grant, err := vault.New(t.Context(), vault.Options{Repository: &Store{tenant: db}, OAuth: &preparationRefresher{},
		Key: bytes.Repeat([]byte{0x5a}, 32), Random: bytes.NewReader(make([]byte, 12)), ClientID: "test-client", Redirect: "https://example.test/yoto/callback"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	if err := grant.Put(t.Context(), now, yoto.Token{AccessToken: "test-access", RefreshToken: "test-refresh", Expiry: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
}

func TestCutoverUpgradesOnlyWorkingCopy(t *testing.T) {
	t.Parallel()
	for _, version := range []int{1, 2, 7, 14, declaredSchema("tenant")} {
		t.Run(string(rune('A'+version)), func(t *testing.T) {
			t.Parallel()
			testCutoverUpgrade(t, version)
		})
	}
}

func testCutoverUpgrade(t *testing.T, version int) {
	t.Helper()
	request := cutoverFixture(t, version)
	live := filepath.Join(request.DataDir, "tenants", "default.db")
	before, err := os.ReadFile(live)
	if err != nil {
		t.Fatal(err)
	}
	report, err := freezeCombinedStore(t.Context(), request, testRecoverySync)
	if err != nil {
		t.Fatal(err)
	}
	if report.State != "frozen" || report.OriginalSchema != version {
		t.Fatal("incorrect frozen evidence")
	}
	after, err := os.ReadFile(live)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("live combined source was changed", err)
	}
	if _, err := Open(t.Context(), request.DataDir); !errors.Is(err, ErrSeparatedLayout) {
		t.Fatal("incomplete cutover allowed combined runtime", err)
	}
	if err := os.Remove(live); err != nil {
		t.Fatal(err)
	}
	if _, err := freezeCombinedStore(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal("resume required live source", err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadActiveLayout(t.Context(), request.DataDir); err != nil {
		t.Fatal(err)
	}
}

func TestCutoverCaptureIncludesCommittedWAL(t *testing.T) {
	t.Parallel()
	request := cutoverFixture(t, declaredSchema("tenant"))
	live := filepath.Join(request.DataDir, "tenants", "default.db")
	db, err := openDatabase(t.Context(), live)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.close(context.Background()) }()
	if err := (&Store{tenant: db}).BeginRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	// No writer runs during capture, but keep the handle open so committed WAL
	// frames have not been folded into the base file by close.
	if _, err := freezeCombinedStore(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	snapshot, err := openFrozenSnapshot(t.Context(), filepath.Join(request.DataDir, "cutover", "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = snapshot.Close() }()
	assertVersion(t, snapshot, declaredSchema("tenant"))
	var source, frozen string
	if err := db.read.QueryRowContext(t.Context(), testSQL(t, "cutover_account.sql")).Scan(&source); err != nil {
		t.Fatal(err)
	}
	if err := snapshot.QueryRowContext(t.Context(), testSQL(t, "cutover_account.sql")).Scan(&frozen); err != nil {
		t.Fatal(err)
	}
	if source != frozen {
		t.Fatal("capture missed committed WAL account update")
	}
}

func TestCutoverActivatedRetryNeverRecopiesCredential(t *testing.T) {
	t.Parallel()
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(request.DataDir, "cutover", "owners")
	db, err := openDatabase(t.Context(), filepath.Join(root, "account.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.write.ExecContext(t.Context(), testSQL(t, "separation_tamper_account.sql")); err != nil {
		t.Fatal(err)
	}
	if err := db.close(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, err := fingerprintSnapshot(t.Context(), filepath.Join(root, "account.db"))
	if err != nil {
		t.Fatal(err)
	}
	// A refresh or archival may already have made all frozen evidence obsolete.
	if err := os.Remove(filepath.Join(request.DataDir, "cutover", "source.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := activateOwnerStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if err := matchPreparationSource(t.Context(), filepath.Join(root, "account.db"), before); err != nil {
		t.Fatal("activation replayed old grant", err)
	}
	if _, err := freezeCombinedStore(t.Context(), request, testRecoverySync); err == nil {
		t.Fatal("active layout was refrozen")
	}
	if err := abandonCutover(t.Context(), request.DataDir, filepath.Join(request.DataDir, "retained"), testRecoverySync); err == nil {
		t.Fatal("active layout was abandoned")
	}
}

func TestCutoverPublicDurabilityFailsClosed(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "linux" {
		t.Skip("unsupported-platform check")
	}
	request := cutoverFixture(t, declaredSchema("tenant"))
	if _, err := ActivateOwnerStores(t.Context(), request); !errors.Is(err, ErrRecoveryDurability) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(request.DataDir, "cutover")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unsupported cutover wrote artifacts")
	}
}
