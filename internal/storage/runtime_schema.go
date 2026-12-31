package storage

import (
	"context"
	"errors"
	"path/filepath"

	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/foundationdb"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
	"kitandbard/internal/storage/studiodb"
)

// upgradeRuntimeOwner moves an active owner store to the declared schema like the combined
// store: a pre-migration backup, then each newer migration in its own transaction.
// It refuses an empty file rather than rebuilding singleton/vault state, and a newer one.
func upgradeRuntimeOwner(ctx context.Context, db *database, owner, root string) error {
	var version int
	if err := db.read.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil {
		return err
	}
	if version < 1 {
		return errors.New("unsupported active owner schema")
	}
	steps, err := loadMigrations(owner)
	if err != nil {
		return err
	}
	return migrate(ctx, db.write, steps, filepath.Join(root, "backups", "pre-migration"), owner)
}

// validateRuntimeOwner accepts only the declared schema, its exact objects and its singletons.
func validateRuntimeOwner(ctx context.Context, db *database, owner string) error {
	var version int
	if err := db.read.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil {
		return err
	}
	if version != declaredSchema(owner) {
		return errors.New("unsupported active owner schema")
	}
	if err := checkPreparedSchema(ctx, db.read, owner); err != nil {
		return err
	}
	if err := checkPreparedIntegrity(ctx, db.read); err != nil {
		return err
	}
	switch owner {
	case "foundation":
		return validateFoundationOwner(ctx, db)
	case "account":
		for _, grant := range []int64{GrantPlayers, GrantStudio} {
			if _, err := accountdb.New(db.read).Account(ctx, grant); err != nil {
				return err
			}
		}
		return nil
	case "library":
		q := librarydb.New(db.read)
		if _, err := q.LibrarySyncedAt(ctx); err != nil {
			return err
		}
		_, err := q.RelationshipRevision(ctx)
		return err
	case "players":
		q := playersdb.New(db.read)
		if _, err := q.PlayerRevision(ctx); err != nil {
			return err
		}
		_, err := q.BatteryConfig(ctx)
		return err
	case "studio":
		_, err := studiodb.New(db.read).StudioDraftCount(ctx)
		return err
	default:
		return errors.New("unsupported runtime owner")
	}
}

func validateFoundationOwner(ctx context.Context, db *database) error {
	q := foundationdb.New(db.read)
	if _, err := q.AdminCount(ctx); err != nil {
		return err
	}
	if _, err := q.GetCheckinSettings(ctx); err != nil {
		return err
	}
	_, err := q.GetOAuthSettings(ctx)
	return err
}
