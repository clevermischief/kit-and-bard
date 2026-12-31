package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/cutoverdb"
	"kitandbard/internal/storage/foundationdb"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

// OwnerEvidence records ordered table counts and content digests after copying.
type OwnerEvidence struct {
	Owner  string          `json:"owner"`
	Tables []TableEvidence `json:"tables"`
}

// Preparation is private operator state for an UNACTIVATED set of owner stores.
// Unknown settings remain quarantined in the caller-retained source snapshot.
type Preparation struct {
	Version             int             `json:"version"`
	SourceSchema        int             `json:"source_schema"`
	SourceSHA256        string          `json:"source_sha256"`
	State               string          `json:"state"`
	QuarantinedSettings int64           `json:"quarantined_settings"`
	Owners              []OwnerEvidence `json:"owners"`
}

func (Preparation) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// PrepareOwnerStores copies one frozen current-schema VACUUM snapshot into a private
// staging directory. The caller must retain that snapshot and stop its writers.
// This does not change normal storage.Open, publish an active layout, load keys,
// run the vault, or make these copies available to application requests.
func PrepareOwnerStores(ctx context.Context, snapshotPath, stagingDir string) (Preparation, error) {
	return prepareOwnerStores(ctx, snapshotPath, stagingDir, nil)
}

func prepareOwnerStores(ctx context.Context, snapshotPath, stagingDir string, afterOwner func(string) error) (Preparation, error) {
	source, root, report, err := startPreparation(ctx, snapshotPath, stagingDir)
	if err != nil {
		return Preparation{}, err
	}
	defer func() { _ = source.Close() }()
	if report.State == "prepared" {
		verified, err := verifyPreparation(ctx, source, root, report)
		if err == nil {
			err = matchPreparationSource(ctx, snapshotPath, report.SourceSHA256)
		}
		return verified, err
	}
	report.Owners = nil
	for _, owner := range []string{"foundation", "account", "library", "players"} {
		evidence, err := prepareOneOwner(ctx, source, root, owner)
		if err != nil {
			return Preparation{}, fmt.Errorf("prepare %s store: %w", owner, err)
		}
		report.Owners = append(report.Owners, OwnerEvidence{Owner: owner, Tables: evidence})
		if afterOwner != nil {
			if err := afterOwner(owner); err != nil {
				return Preparation{}, err
			}
		}
	}
	// Detect replacement or accidental modification of the supplied source even
	// though the SQL reader itself is immutable and never opens a WAL file.
	if err := matchPreparationSource(ctx, snapshotPath, report.SourceSHA256); err != nil {
		return Preparation{}, err
	}
	report.State = "prepared"
	if err := savePreparation(ctx, root, report); err != nil {
		return Preparation{}, err
	}
	return report, nil
}

func prepareOneOwner(ctx context.Context, source *sql.DB, root, owner string) ([]TableEvidence, error) {
	target, err := openPreparedOwner(ctx, root, owner)
	if err != nil {
		return nil, err
	}
	// Private copies may contain the single-use credential and pending marker.
	// Commit with full durability before recording completion evidence.
	_, copyErr := target.write.ExecContext(ctx, mustSQL("sql/sync-full.sql"))
	var evidence []TableEvidence
	if copyErr == nil {
		evidence, copyErr = copyPreparedOwner(ctx, source, target, owner)
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return evidence, errors.Join(copyErr, target.close(cleanup))
}

func openPreparedOwner(ctx context.Context, root, owner string) (*database, error) {
	target, err := openDatabase(ctx, filepath.Join(root, owner+".db"))
	if err != nil {
		return nil, err
	}
	if err := initializePreparedOwner(ctx, target, owner); err != nil {
		return nil, errors.Join(err, target.close(context.WithoutCancel(ctx)))
	}
	return target, nil
}

func initializePreparedOwner(ctx context.Context, target *database, owner string) error {
	var version int
	if err := target.read.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil {
		return err
	}
	steps, err := loadMigrations(owner)
	if err != nil || len(steps) == 0 {
		return errors.Join(err, errors.New("unsupported owner preparation schema"))
	}
	if version == len(steps) {
		return checkPreparedSchema(ctx, target.read, owner)
	}
	if version != 0 {
		return errors.New("unsupported prepared owner schema")
	}
	// These are disposable, unactivated targets built at the declared schema; the frozen
	// source is retained. They are not ordinary stores undergoing an in-place upgrade.
	for _, step := range steps {
		if err := applyMigration(ctx, target.write, step); err != nil {
			return err
		}
	}
	return checkPreparedSchema(ctx, target.read, owner)
}

func ownerCopyTables(owner string, source, target cutoverdb.DBTX) []preparedTable {
	q := cutoverdb.New(source)
	switch owner {
	case "foundation":
		return foundationCopyTables(q, foundationdb.New(target))
	case "account":
		return accountCopyTables(q, accountdb.New(target))
	case "library":
		return libraryCopyTables(q, librarydb.New(target))
	case "players":
		return playersCopyTables(q, playersdb.New(target))
	default:
		panic("unknown internal preparation owner")
	}
}
