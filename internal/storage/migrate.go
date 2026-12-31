package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

//go:embed migrations/*/*.sql sql/*.sql
var schemaFiles embed.FS

type migration struct {
	version int
	body    string
}

func mustSQL(name string) string {
	body, err := schemaFiles.ReadFile(name)
	if err != nil {
		panic(err) // Static build-time resource; never supplied by a caller.
	}
	return string(body)
}

func loadMigrations(kind string) ([]migration, error) {
	entries, err := fs.ReadDir(schemaFiles, "migrations/"+kind)
	if err != nil {
		return nil, err
	}
	var result []migration
	for _, entry := range entries {
		number, _, ok := strings.Cut(entry.Name(), "_")
		version, err := strconv.Atoi(number)
		if err != nil || !ok || version != len(result)+1 {
			return nil, fmt.Errorf("nonsequential %s migration %s", kind, entry.Name())
		}
		result = append(result, migration{version, mustSQL("migrations/" + kind + "/" + entry.Name())})
	}
	return result, nil
}

func migrate(ctx context.Context, db *sql.DB, steps []migration, backupDir, label string) error {
	var version int
	if err := db.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil {
		return err
	}
	if version > len(steps) {
		return fmt.Errorf("database schema %d is newer than supported %d; use a newer binary", version, len(steps))
	}
	if version == len(steps) {
		return nil
	}
	// Snapshot existing files, including version-zero files, before modifying them.
	if err := backup(ctx, db, backupDir, label); err != nil {
		return fmt.Errorf("pre-migration backup: %w", err)
	}
	for _, step := range steps[version:] {
		if err := applyMigration(ctx, db, step); err != nil {
			return fmt.Errorf("migration %d: %w", step.version, err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, step migration) error {
	tx, err := db.BeginTx(ctx, nil) // Writer DSN makes this BEGIN IMMEDIATE.
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, step.body); err != nil {
		return err
	}
	var version int
	if err := tx.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil {
		return err
	}
	if version != step.version {
		return errors.New("migration did not set its schema version")
	}
	return tx.Commit()
}
