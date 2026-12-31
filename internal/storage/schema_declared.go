package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"

	"kitandbard/internal/storage/cutoverdb"
)

// Separation accepts only the schema this binary declares: the newest combined
// (tenant) migration for the frozen source and each owner's newest migration for its
// store. Versions and digests come from the embedded migrations, so adding a table needs
// no hand-kept version or hash; TestSeparationPlacesEveryCombinedTable makes every new
// combined table name its owner store or say why it stays behind.

// schemaKind maps a preparation owner to its migration set; the frozen source is a tenant file.
func schemaKind(owner string) string {
	if owner == "source" {
		return "tenant"
	}
	return owner
}

// declaredSchema is the newest embedded migration version for a migration set.
func declaredSchema(kind string) int {
	steps, err := loadMigrations(kind)
	if err != nil {
		panic(err) // Static build-time resource; never supplied by a caller.
	}
	return len(steps)
}

// declaredSchemaDigest applies the embedded migrations to a private in-memory database
// and digests the result exactly as checkPreparedSchema digests a real file.
func declaredSchemaDigest(ctx context.Context, kind string) (string, error) {
	steps, err := loadMigrations(kind)
	if err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1) // Every connection to :memory: is a separate database.
	for _, step := range steps {
		if err := applyMigration(ctx, db, step); err != nil {
			return "", err
		}
	}
	return schemaDigest(ctx, db)
}

// schemaDigest hashes each non-sqlite_ sqlite_schema object ordered by type/name as
// type + NUL + name + NUL + SQL + LF, so an extra private table or index changes it.
func schemaDigest(ctx context.Context, db cutoverdb.DBTX) (string, error) {
	rows, err := db.QueryContext(ctx, mustSQL("sql/schema-objects.sql"))
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	digest := sha256.New()
	for rows.Next() {
		var kind, name string
		var definition sql.NullString
		if err := rows.Scan(&kind, &name, &definition); err != nil {
			return "", err
		}
		_, _ = digest.Write([]byte(kind + "\x00" + name + "\x00" + definition.String + "\n"))
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func checkPreparedSchema(ctx context.Context, db cutoverdb.DBTX, owner string) error {
	got, err := schemaDigest(ctx, db)
	if err != nil {
		return err
	}
	want, err := declaredSchemaDigest(ctx, schemaKind(owner))
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("prepared owner schema differs from its declared schema")
	}
	return nil
}
