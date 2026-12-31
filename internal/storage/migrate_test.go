package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"

	"kitandbard/internal/storage/tenantdb"
)

func TestMigrationRollbackAndUpgradeFromPreviousVersion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	if err := s.PutSetting(t.Context(), "theme", json.RawMessage(`"dark"`)); err != nil {
		t.Fatal(err)
	}
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	steps = steps[:1] // This fixture exercises upgrades from the original version-one schema.
	backupDir := filepath.Join(root, "backups", "pre-migration")
	broken := append(steps, migration{2, testSQL(t, "002_broken.sql")})
	if err := migrate(t.Context(), s.tenant.write, broken, backupDir, "tenant"); err == nil {
		t.Fatal("broken migration accepted")
	}
	assertVersion(t, s.tenant.write, 1)
	var count int
	if err := s.tenant.read.QueryRowContext(t.Context(), testSQL(t, "check_rollback.sql")).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed migration left schema changes: %d %v", count, err)
	}
	upgraded := append(steps, migration{2, testSQL(t, "002_index.sql")})
	if err := migrate(t.Context(), s.tenant.write, upgraded, backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, 2)
	if value, found, err := s.Setting(t.Context(), "theme"); err != nil || !found || string(value) != `"dark"` {
		t.Fatalf("upgrade lost setting: %s %v %v", value, found, err)
	}
	if err := migrate(t.Context(), s.tenant.write, upgraded, backupDir, "tenant"); err != nil {
		t.Fatalf("repeated migration: %v", err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backupDir, "tenant"); err == nil {
		t.Fatal("older binary accepted a newer database")
	}
	assertMigrationBackups(t, backupDir)
}

func previousVersionStore(t *testing.T, root string) *Store {
	t.Helper()
	db, err := openDatabase(t.Context(), filepath.Join(root, "previous.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), db.write, steps[:1], filepath.Join(root, "backups", "pre-migration"), "tenant"); err != nil {
		t.Fatal(err)
	}
	return &Store{tenant: db, libraryGate: make(chan struct{}, 1)}
}

func TestAuthMigrationUpgradesRealPreviousSchema(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	if err := s.PutSetting(t.Context(), "theme", json.RawMessage(`"dim"`)); err != nil {
		t.Fatal(err)
	}
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps[:2], filepath.Join(root, "backups", "pre-migration"), "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, 2)
	if value, found, err := s.Setting(t.Context(), "theme"); err != nil || !found || string(value) != `"dim"` {
		t.Fatal("auth migration lost household settings")
	}
	account, err := s.Account(t.Context())
	if err != nil || account.Status != "not_linked" || len(account.RefreshCipher) != 0 {
		t.Fatal("bad initial account state")
	}
	if count, err := s.UserCount(t.Context()); err != nil || count != 0 {
		t.Fatal("migration created a user")
	}
}

func assertMigrationBackups(t *testing.T, backupDir string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(backupDir, "tenant-*.db"))
	if err != nil || len(paths) != 3 {
		t.Fatalf("backups: %v %v", paths, err)
	}
	var saved int
	for _, path := range paths {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		assertVersion(t, db, 0, 1)
		value, err := tenantdb.New(db).GetSetting(t.Context(), tenantdb.GetSettingParams{TenantID: "default", Key: "theme"})
		if err == nil && value == `"dark"` {
			saved++
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if saved != 2 {
		t.Fatalf("expected both version-one snapshots to preserve settings, got %d", saved)
	}
}

func assertVersion(t *testing.T, db *sql.DB, allowed ...int) {
	t.Helper()
	var version int
	if err := db.QueryRowContext(t.Context(), mustSQL("sql/version.sql")).Scan(&version); err != nil {
		t.Fatal(err)
	}
	for _, want := range allowed {
		if version == want {
			return
		}
	}
	t.Fatalf("schema version %d, want one of %v", version, allowed)
}

func TestBackupRetentionPreservesThreeReadableCopies(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := openTestStore(t, root)
	if err := s.PutSetting(t.Context(), "timezone", json.RawMessage(`"UTC"`)); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "backups", "pre-migration")
	for i := 0; i < 5; i++ {
		if err := backup(t.Context(), s.tenant.write, dir, "tenant"); err != nil {
			t.Fatal(err)
		}
	}
	paths, err := filepath.Glob(filepath.Join(dir, "tenant-*.db"))
	if err != nil || len(paths) != 3 {
		t.Fatalf("expected three retained copies: %v %v", paths, err)
	}
	for _, path := range paths {
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		value, err := tenantdb.New(db).GetSetting(t.Context(), tenantdb.GetSettingParams{
			TenantID: "default", Key: "timezone",
		})
		if err != nil || value != `"UTC"` {
			t.Errorf("snapshot lost setting: %s %v", value, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestOwnerStoreMigrationsRollbackAndForwardRepair exercises clean migration,
// broken-migration rollback, pre-migration snapshot preservation, valid forward
// repair, and older-binary refusal across all five post-cutover owner stores.
func TestOwnerStoreMigrationsRollbackAndForwardRepair(t *testing.T) {
	t.Parallel()
	for _, owner := range []string{"foundation", "account", "library", "players", "studio"} {
		t.Run(owner, func(t *testing.T) {
			t.Parallel()
			assertOwnerStoreMigrationCycle(t, owner)
		})
	}
}

func assertOwnerStoreMigrationCycle(t *testing.T, owner string) {
	t.Helper()
	root := t.TempDir()
	backupDir := filepath.Join(root, "backups", "pre-migration")
	steps, err := loadMigrations(owner)
	if err != nil || len(steps) == 0 {
		t.Fatalf("loadMigrations(%s): %d %v", owner, len(steps), err)
	}
	db, err := openDatabase(t.Context(), filepath.Join(root, owner+".db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })

	// 1. Clean database migrates to current owner schema version N.
	if err := migrate(t.Context(), db.write, steps, backupDir, owner); err != nil {
		t.Fatalf("clean migrate %s: %v", owner, err)
	}
	baseVersion := len(steps)
	assertVersion(t, db.write, baseVersion)

	// 2. Broken next migration (N+1) must roll back cleanly without leaving schema changes.
	nextVersion := baseVersion + 1
	brokenSQL := "CREATE TABLE should_roll_back (id INTEGER PRIMARY KEY);\nINSERT INTO missing_table (id) VALUES (1);\nPRAGMA user_version = " +
		strconv.Itoa(nextVersion) + ";\n"
	brokenSteps := append(append([]migration(nil), steps...), migration{nextVersion, brokenSQL})
	if err := migrate(t.Context(), db.write, brokenSteps, backupDir, owner); err == nil {
		t.Fatalf("broken %s migration v%d was accepted", owner, nextVersion)
	}
	assertVersion(t, db.write, baseVersion)
	assertNoRollbackLeftover(t, db, owner)

	// 3. Valid forward-repair migration (N+1) succeeds and older binary refuses v(N+1).
	repairSQL := "CREATE TABLE owner_forward_repair_marker (id INTEGER PRIMARY KEY);\nPRAGMA user_version = " +
		strconv.Itoa(nextVersion) + ";\n"
	repairSteps := append(append([]migration(nil), steps...), migration{nextVersion, repairSQL})
	if err := migrate(t.Context(), db.write, repairSteps, backupDir, owner); err != nil {
		t.Fatalf("forward-repair %s migration v%d: %v", owner, nextVersion, err)
	}
	assertVersion(t, db.write, nextVersion)
	if err := migrate(t.Context(), db.write, steps, backupDir, owner); err == nil {
		t.Fatalf("older %s binary accepted newer schema v%d", owner, nextVersion)
	}
	snapshots, err := filepath.Glob(filepath.Join(backupDir, owner+"-*.db"))
	if err != nil || len(snapshots) < 2 {
		t.Fatalf("expected pre-migration snapshots for %s, got %v (err=%v)", owner, snapshots, err)
	}
}

func assertNoRollbackLeftover(t *testing.T, db *database, owner string) {
	t.Helper()
	var leftover int
	if err := db.read.QueryRowContext(t.Context(), testSQL(t, "check_rollback.sql")).Scan(&leftover); err != nil || leftover != 0 {
		t.Fatalf("broken %s migration left schema table behind: count=%d err=%v", owner, leftover, err)
	}
}
