package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPreparedArtifactsAreVerifiedWithoutRepairOrFallback(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(*testing.T, string, string)
	}{
		{"changed ciphertext", func(t *testing.T, _, root string) {
			mutatePreparedSQL(t, root, "account", "separation_tamper_account.sql")
		}},
		{"unexpected table", func(t *testing.T, _, root string) {
			mutatePreparedSQL(t, root, "library", "separation_tamper_schema.sql")
		}},
		{"unexpected setting", func(t *testing.T, _, root string) {
			mutatePreparedSQL(t, root, "players", "separation_tamper_settings.sql")
		}},
		{"missing target", func(t *testing.T, _, root string) { removePreparationFile(t, filepath.Join(root, "account.db")) }},
		{"lost checkpoint", func(t *testing.T, _, root string) { removePreparationFile(t, filepath.Join(root, "preparation.json")) }},
		{"truncated checkpoint", func(t *testing.T, _, root string) {
			writePreparationTestFile(t, filepath.Join(root, "preparation.json"), `{"version":1`)
		}},
		{"trailing checkpoint", func(t *testing.T, _, root string) {
			appendPreparationTestFile(t, filepath.Join(root, "preparation.json"), `{}`)
		}},
		{"changed frozen source", func(t *testing.T, source, _ string) { appendPreparationTestFile(t, source, " ") }},
		{"source sidecar", func(t *testing.T, source, _ string) {
			writePreparationTestFile(t, source+"-wal", "not a frozen snapshot")
		}},
		{"active layout present", func(t *testing.T, _, root string) {
			writePreparationTestFile(t, filepath.Join(root, "layout.json"), `{}`)
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			source, staging := preparationFixture(t)
			if _, err := PrepareOwnerStores(t.Context(), source, staging); err != nil {
				t.Fatal(err)
			}
			test.mutate(t, source, staging)
			if _, err := PrepareOwnerStores(t.Context(), source, staging); err == nil {
				t.Fatal("invalid preparation was accepted or silently rebuilt")
			}
		})
	}
}

func TestInvalidMetadataRollsBackWholeOwnerAndCannotBecomePrepared(t *testing.T) {
	t.Parallel()
	source, staging := preparationFixture(t)
	mutatePreparedSQL(t, filepath.Dir(source), "frozen", "separation_invalid_details.sql")
	if _, err := PrepareOwnerStores(t.Context(), source, staging); err == nil {
		t.Fatal("mismatched cached card was accepted")
	}
	db := preparedReader(t, staging, "library")
	tables := ownerCopyTables("library", db, db)
	for _, table := range tables {
		evidence, err := scanPreparedTable(t.Context(), table, false)
		if err != nil || evidence.Rows != 0 {
			t.Fatal("failed library copy left partial state", err)
		}
	}
	if _, err := PrepareOwnerStores(t.Context(), source, staging); err == nil {
		t.Fatal("invalid frozen source was accepted on restart")
	}
}

func TestPreparationRefusesUnknownSourceTablesBeforeCreatingOwners(t *testing.T) {
	t.Parallel()
	source, staging := preparationFixture(t)
	mutatePreparedSQL(t, filepath.Dir(source), "frozen", "separation_tamper_schema.sql")
	if _, err := PrepareOwnerStores(t.Context(), source, staging); err == nil {
		t.Fatal("unknown source state was silently omitted")
	}
	entries, err := os.ReadDir(staging)
	if err != nil || len(entries) != 0 {
		t.Fatal("unknown source schema produced prepared owner state")
	}
}

func TestPreparationCancellationAndUnsafePathsFailBeforeCopy(t *testing.T) {
	t.Parallel()
	source, staging := preparationFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := PrepareOwnerStores(ctx, source, staging); err == nil {
		t.Fatal("cancelled preparation succeeded")
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatal("cancelled preparation constructed owner state")
	}
	if _, err := PrepareOwnerStores(t.Context(), source, filepath.Dir(source)); err == nil {
		t.Fatal("preparation accepted a source inside its target directory")
	}
	for _, owner := range []string{"foundation", "account", "library", "players"} {
		if _, err := os.Stat(filepath.Join(staging, owner+".db")); !os.IsNotExist(err) {
			t.Fatal("rejected preparation constructed owner database")
		}
	}
}

func mutatePreparedSQL(t *testing.T, root, owner, fixture string) {
	t.Helper()
	db, err := openDatabase(t.Context(), filepath.Join(root, owner+".db"))
	if err != nil {
		t.Fatal(err)
	}
	_, changeErr := db.write.ExecContext(t.Context(), testSQL(t, fixture))
	closeErr := db.close(context.Background())
	if changeErr != nil || closeErr != nil {
		t.Fatal("could not mutate test database", changeErr, closeErr)
	}
}

func removePreparationFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func writePreparationTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendPreparationTestFile(t *testing.T, path, body string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.WriteString(body)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatal("could not append test bytes", writeErr, closeErr)
	}
}
