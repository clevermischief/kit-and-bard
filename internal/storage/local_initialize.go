package storage

import (
	"context"
	"database/sql"
	"errors"

	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

func initializeLocalOwner(ctx context.Context, db *database, owner string, allowed bool) error {
	var version int
	if err := db.read.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil {
		return err
	}
	if version != 0 || !allowed {
		return nil
	}
	var count int
	if err := db.read.QueryRowContext(ctx, mustSQL("sql/empty-schema.sql")).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return errors.New("uninitialized owner contains unknown schema")
	}
	steps, err := loadMigrations(owner)
	if err != nil || len(steps) == 0 {
		return errors.Join(err, errors.New("unsupported initial owner schema"))
	}
	if _, err := db.write.ExecContext(ctx, mustSQL("sql/sync-full.sql")); err != nil {
		return err
	}
	tx, err := db.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, step := range steps {
		if _, err := tx.ExecContext(ctx, step.body); err != nil {
			return err
		}
	}
	if err := seedLocalOwner(ctx, tx, owner); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = db.write.ExecContext(ctx, mustSQL("sql/sync-normal.sql"))
	return err
}

func seedLocalOwner(ctx context.Context, tx *sql.Tx, owner string) error {
	switch owner {
	case "foundation":
		return nil
	case "account":
		return accountdb.New(tx).InitializeAccount(ctx)
	case "library":
		q := librarydb.New(tx)
		if err := q.InitializeLibraryState(ctx); err != nil {
			return err
		}
		return q.InitializeRelationshipState(ctx)
	case "players":
		q := playersdb.New(tx)
		if err := q.InitializePlayerCollection(ctx); err != nil {
			return err
		}
		return q.InitializeBatterySettings(ctx)
	case "studio":
		return nil // Starts empty: no singleton rows.
	default:
		return errors.New("unknown initial owner")
	}
}
