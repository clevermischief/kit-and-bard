package storage

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	"kitandbard/internal/storage/tenantdb"
	"kitandbard/internal/vault/credential"
)

// Read the live combined database with SQLite WAL recovery semantics, not
// immutable=1. The caller has stopped all writers before entering this API.
func openCutoverSource(ctx context.Context, path string, immutable bool) (*sql.DB, error) {
	if _, err := regularRecoveryPath(ctx, path); err != nil {
		return nil, err
	}
	u, err := url.Parse(databaseURI(path, true))
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Del("_pragma")
	for _, pragma := range []string{"busy_timeout(5000)", "foreign_keys(ON)", "temp_store(MEMORY)"} {
		q.Add("_pragma", pragma)
	}
	if immutable {
		q.Set("immutable", "1")
	}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func captureCombinedSource(ctx context.Context, request CutoverRequest, report CutoverCheckpoint, syncDir recoverySync) (CutoverCheckpoint, error) {
	root := filepath.Join(request.DataDir, "cutover")
	path := filepath.Join(root, "original.db")
	// A durable capturing checkpoint permits replacing only this inactive copy.
	if err := removeCutoverWork(ctx, path); err != nil {
		return CutoverCheckpoint{}, err
	}
	source, err := openCutoverSource(ctx, filepath.Join(request.DataDir, "tenants", "default.db"), false)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	defer func() { _ = source.Close() }()
	if err := source.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&report.OriginalSchema); err != nil {
		return CutoverCheckpoint{}, err
	}
	if report.OriginalSchema < 1 || report.OriginalSchema > declaredSchema("tenant") {
		return CutoverCheckpoint{}, errors.New("unsupported combined schema")
	}
	if err := checkPreparedIntegrity(ctx, source); err != nil {
		return CutoverCheckpoint{}, err
	}
	if err := vacuumCutoverSnapshot(ctx, source, path, syncDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	report.OriginalSHA256, err = fingerprintSnapshot(ctx, path)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	report.State = "captured"
	if err := writeCutoverJSON(ctx, root, "checkpoint.json", report, syncDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	return report, nil
}

func vacuumCutoverSnapshot(ctx context.Context, source *sql.DB, path string, syncDir recoverySync) error {
	// VACUUM INTO accepts a bound filename. Precreate privately so SQLite cannot
	// briefly publish a credential-bearing file with default permissions.
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := source.ExecContext(ctx, mustSQL("sql/backup.sql"), path+".tmp"); err != nil {
		return err
	}
	if err := syncCutoverFile(ctx, path+".tmp"); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	return syncDir(ctx, filepath.Dir(path))
}

func upgradeCapturedSource(ctx context.Context, root string, report CutoverCheckpoint, syncDir recoverySync) (CutoverCheckpoint, error) {
	work := filepath.Join(root, "working.db")
	if err := removeCutoverWork(ctx, work); err != nil {
		return CutoverCheckpoint{}, err
	}
	original, err := openCutoverSource(ctx, filepath.Join(root, "original.db"), true)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	err = vacuumCutoverSnapshot(ctx, original, work, syncDir)
	if err := errors.Join(err, original.Close()); err != nil {
		return CutoverCheckpoint{}, err
	}
	if err := upgradeCutoverWork(ctx, work, report.OriginalSchema); err != nil {
		return CutoverCheckpoint{}, err
	}
	path := filepath.Join(root, "source.db")
	if err := removeCutoverWork(ctx, path); err != nil {
		return CutoverCheckpoint{}, err
	}
	upgraded, err := openCutoverSource(ctx, work, true)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	err = vacuumCutoverSnapshot(ctx, upgraded, path, syncDir)
	if err := errors.Join(err, upgraded.Close()); err != nil {
		return CutoverCheckpoint{}, err
	}
	report.SourceSHA256, err = fingerprintSnapshot(ctx, path)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	report.State = "frozen"
	if err := writeCutoverJSON(ctx, root, "checkpoint.json", report, syncDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	return report, nil
}

func upgradeCutoverWork(ctx context.Context, path string, version int) error {
	db, err := openDatabase(ctx, path)
	if err != nil {
		return err
	}
	steps, upgradeErr := loadMigrations("tenant")
	if upgradeErr == nil {
		_, upgradeErr = db.write.ExecContext(ctx, mustSQL("sql/sync-full.sql"))
	}
	if upgradeErr == nil {
		for _, step := range steps[version:] {
			if upgradeErr = applyMigration(ctx, db.write, step); upgradeErr != nil {
				break
			}
		}
	}
	return errors.Join(upgradeErr, db.close(context.WithoutCancel(ctx)))
}

func verifyOriginalSnapshot(ctx context.Context, root string, report CutoverCheckpoint) error {
	path := filepath.Join(root, "original.db")
	if err := matchPreparationSource(ctx, path, report.OriginalSHA256); err != nil {
		return err
	}
	db, err := openImmutableDatabase(ctx, path, report.OriginalSchema)
	if err != nil {
		return err
	}
	return errors.Join(checkPreparedIntegrity(ctx, db), db.Close())
}

func verifyCutoverSource(ctx context.Context, request CutoverRequest, report CutoverCheckpoint) error {
	key, err := recoveryKeyBinding(ctx, request.MasterKeyFile)
	if err != nil {
		return err
	}
	if key != report.KeySHA256 {
		return errors.New("cutover master key changed")
	}
	path := filepath.Join(request.DataDir, "cutover", "source.db")
	if err := matchPreparationSource(ctx, path, report.SourceSHA256); err != nil {
		return err
	}
	db, err := openFrozenSnapshot(ctx, path)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := checkPreparedIntegrity(ctx, db); err != nil {
		return err
	}
	ciphers, err := tenantdb.New(db).GrantCiphers(ctx)
	if err != nil {
		return err
	}
	material, err := readRecoveryKey(ctx, request.MasterKeyFile)
	if err != nil {
		return err
	}
	defer clear(material)
	for _, cipher := range ciphers { // Every grant must open with the key that moves with it.
		if err := credential.Validate(material, cipher); err != nil {
			return err
		}
	}
	return nil
}

func removeCutoverWork(ctx context.Context, path string) error {
	for _, suffix := range []string{"", ".tmp", "-wal", "-shm", "-journal"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := path + suffix
		if _, err := regularRecoveryPath(ctx, name); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if err := os.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

func syncCutoverFile(ctx context.Context, path string) error {
	if _, err := regularRecoveryPath(ctx, path); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close(), ctx.Err())
}

func syncPreparedTargets(ctx context.Context, root string, syncDir recoverySync) error {
	for _, owner := range []string{"foundation", "account", "library", "players"} {
		path := filepath.Join(root, owner+".db")
		if err := validateSnapshotFile(ctx, path); err != nil {
			return err
		}
		if err := syncCutoverFile(ctx, path); err != nil {
			return err
		}
	}
	if err := syncCutoverFile(ctx, filepath.Join(root, "preparation.json")); err != nil {
		return err
	}
	return syncDir(ctx, root)
}
