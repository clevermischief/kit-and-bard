package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
)

// leftBehindTables are combined tables that deliberately have no owner store, each with
// the reason. Empty today: every combined table is copied by an owner.
var leftBehindTables = map[string]string{}

// A new combined table must either be copied by an owner's preparation (its copy query,
// owner migration and preparedTable entry) or be listed in leftBehindTables with a reason.
func TestSeparationPlacesEveryCombinedTable(t *testing.T) {
	t.Parallel()
	combined := declaredTables(t, "tenant")
	placed := map[string]string{}
	for _, owner := range []string{"foundation", "account", "library", "players"} {
		owned := declaredTables(t, owner)
		for _, table := range ownerCopyTables(owner, nil, nil) {
			if table.name == "card_usage" {
				continue // A projection of library_cards.played_at into players.
			}
			if !slices.Contains(owned, table.name) {
				t.Errorf("%s copies %s but its owner schema has no such table", owner, table.name)
			}
			placed[table.name] = owner
		}
	}
	for _, table := range combined {
		_, copied := placed[table]
		_, left := leftBehindTables[table]
		if copied == left {
			t.Errorf("combined table %s must be copied by exactly one owner or listed in leftBehindTables", table)
		}
	}
}

func TestDeclaredSchemaMatchesEveryMigrationSet(t *testing.T) {
	t.Parallel()
	for _, owner := range []string{"source", "foundation", "account", "library", "players"} {
		db := declaredDatabase(t, schemaKind(owner))
		if err := checkPreparedSchema(t.Context(), db, owner); err != nil {
			t.Fatalf("%s: %v", owner, err)
		}
		if _, err := db.ExecContext(t.Context(), testSQL(t, "declared_extra_table.sql")); err != nil {
			t.Fatal(err)
		}
		if checkPreparedSchema(t.Context(), db, owner) == nil {
			t.Fatalf("%s accepted an extra private table", owner)
		}
	}
}

func declaredDatabase(t *testing.T, kind string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	steps, err := loadMigrations(kind)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if err := applyMigration(t.Context(), db, step); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func declaredTables(t *testing.T, kind string) []string {
	t.Helper()
	rows, err := declaredDatabase(t, kind).QueryContext(t.Context(), testSQL(t, "declared_tables.sql"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

func TestRuntimeOwnerUpgradeRefusesEmptyAndNewerStores(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	db, err := openDatabase(t.Context(), filepath.Join(root, "players.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })
	if upgradeRuntimeOwner(t.Context(), db, "players", root) == nil {
		t.Fatal("empty owner store was upgraded instead of refused")
	}
	steps, err := loadMigrations("players")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if err := applyMigration(t.Context(), db.write, step); err != nil {
			t.Fatal(err)
		}
	}
	if err := upgradeRuntimeOwner(t.Context(), db, "players", root); err != nil {
		t.Fatalf("current owner store: %v", err)
	}
	if _, err := db.write.ExecContext(t.Context(), testSQL(t, "declared_future_version.sql")); err != nil {
		t.Fatal(err)
	}
	if upgradeRuntimeOwner(t.Context(), db, "players", root) == nil {
		t.Fatal("newer owner store was accepted")
	}
}

// Once an owner has a second migration, an active store one version behind must upgrade
// in place, keep a pre-migration backup and match the declared schema exactly.
func TestRuntimeOwnerUpgradesOneVersionBehind(t *testing.T) {
	t.Parallel()
	upgraded := 0
	for _, owner := range []string{"foundation", "account", "library", "players"} {
		steps, err := loadMigrations(owner)
		if err != nil {
			t.Fatal(err)
		}
		if len(steps) >= 2 {
			assertOwnerUpgrade(t, owner, steps)
			upgraded++
		}
	}
	if upgraded == 0 {
		t.Skip("every owner store is still at its first migration")
	}
}

func assertOwnerUpgrade(t *testing.T, owner string, steps []migration) {
	t.Helper()
	root := t.TempDir()
	db, err := openDatabase(t.Context(), filepath.Join(root, owner+".db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })
	for _, step := range steps[:len(steps)-1] {
		if err := applyMigration(t.Context(), db.write, step); err != nil {
			t.Fatal(err)
		}
	}
	if err := upgradeRuntimeOwner(t.Context(), db, owner, root); err != nil {
		t.Fatalf("%s upgrade: %v", owner, err)
	}
	if err := checkPreparedSchema(t.Context(), db.read, owner); err != nil {
		t.Fatalf("%s upgraded schema: %v", owner, err)
	}
	backups, err := filepath.Glob(filepath.Join(root, "backups", "pre-migration", owner+"-*.db"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("%s upgrade kept %d pre-migration backups: %v", owner, len(backups), err)
	}
}
