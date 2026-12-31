package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"kitandbard/internal/storage/cutoverdb"
)

func startPreparation(ctx context.Context, snapshotPath, stagingDir string) (*sql.DB, string, Preparation, error) {
	snapshot, root, err := preparationPaths(snapshotPath, stagingDir)
	if err != nil {
		return nil, "", Preparation{}, err
	}
	fingerprint, err := fingerprintSnapshot(ctx, snapshot)
	if err != nil {
		return nil, "", Preparation{}, err
	}
	report, err := loadPreparation(ctx, root, fingerprint)
	if err != nil {
		return nil, "", Preparation{}, err
	}
	source, err := openFrozenSnapshot(ctx, snapshot)
	if err != nil {
		return nil, "", Preparation{}, err
	}
	unknown, err := cutoverdb.New(source).UnknownSettingsCount(ctx)
	if err == nil && report.State == "prepared" && report.QuarantinedSettings != unknown {
		err = errors.New("prepared checkpoint has mismatched quarantine evidence")
	}
	report.QuarantinedSettings = unknown
	if err == nil && report.State == "copying" {
		err = savePreparation(ctx, root, report)
	}
	if err != nil {
		return nil, "", Preparation{}, errors.Join(err, source.Close())
	}
	return source, root, report, nil
}

func preparationPaths(snapshotPath, stagingDir string) (string, string, error) {
	root, err := filepath.Abs(stagingDir)
	if err != nil || stagingDir == "" {
		return "", "", errors.New("private staging directory is required")
	}
	snapshot, err := filepath.Abs(snapshotPath)
	if err != nil || snapshotPath == "" {
		return "", "", errors.New("frozen snapshot path is required")
	}
	relative, err := filepath.Rel(root, snapshot)
	if err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return "", "", errors.New("snapshot must be outside the staging directory")
	}
	return snapshot, root, nil
}

func openFrozenSnapshot(ctx context.Context, path string) (*sql.DB, error) {
	db, err := openImmutableDatabase(ctx, path, declaredSchema("tenant"))
	if err != nil {
		return nil, err
	}
	if err := checkPreparedSchema(ctx, db, "source"); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

func openImmutableDatabase(ctx context.Context, path string, expected int) (*sql.DB, error) {
	u, err := url.Parse(databaseURI(path, true))
	if err != nil {
		return nil, err
	}
	query := u.Query()
	query.Del("_pragma") // Never attempt to change a snapshot's journal mode.
	for _, pragma := range []string{"query_only(ON)", "busy_timeout(5000)", "foreign_keys(ON)", "temp_store(MEMORY)"} {
		query.Add("_pragma", pragma)
	}
	query.Set("immutable", "1")
	u.RawQuery = query.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	var version int
	if err := db.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil || version != expected {
		return nil, errors.Join(err, errors.New("unexpected frozen database schema"), db.Close())
	}
	return db, nil
}

func fingerprintSnapshot(ctx context.Context, path string) (string, error) {
	if err := validateSnapshotFile(ctx, path); err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	digest := sha256.New()
	buffer := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buffer)
		_, _ = digest.Write(buffer[:n])
		if errors.Is(err, io.EOF) {
			return hex.EncodeToString(digest.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

func validateSnapshotFile(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(err, errors.New("snapshot must be a regular file"))
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(path + suffix); !errors.Is(err, os.ErrNotExist) {
			return errors.New("snapshot must not have SQLite sidecars")
		}
	}
	return nil
}

func matchPreparationSource(ctx context.Context, path, want string) error {
	got, err := fingerprintSnapshot(ctx, path)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("frozen snapshot changed during preparation")
	}
	return nil
}

func loadPreparation(ctx context.Context, root, fingerprint string) (Preparation, error) {
	if err := validateStagingDirectory(ctx, root); err != nil {
		return Preparation{}, err
	}
	raw, err := readPreparationFile(ctx, root)
	if errors.Is(err, os.ErrNotExist) {
		entries, err := os.ReadDir(root)
		if err != nil || len(entries) != 0 {
			return Preparation{}, errors.Join(err, errors.New("nonempty staging directory has no checkpoint"))
		}
		return Preparation{Version: 1, SourceSchema: declaredSchema("tenant"), SourceSHA256: fingerprint, State: "copying"}, nil
	}
	if err != nil {
		return Preparation{}, err
	}
	var report Preparation
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&report) != nil || report.Version != 1 || report.SourceSchema != declaredSchema("tenant") ||
		report.SourceSHA256 != fingerprint || (report.State != "copying" && report.State != "prepared") {
		return Preparation{}, errors.New("invalid or mismatched preparation checkpoint")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return Preparation{}, errors.New("invalid trailing preparation data")
	}
	return report, ctx.Err()
}

func readPreparationFile(ctx context.Context, root string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(root, "preparation.json"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	if len(raw) > 64<<10 {
		return nil, errors.New("preparation checkpoint exceeds limit")
	}
	return raw, errors.Join(err, ctx.Err())
}

func validateStagingDirectory(ctx context.Context, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.Join(err, errors.New("staging directory must be private and local"))
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() || !preparationFilename(entry.Name()) {
			return errors.New("unexpected file in owner staging directory")
		}
	}
	return nil
}

func preparationFilename(name string) bool {
	if name == "preparation.json" || (strings.HasPrefix(name, ".preparation-") && strings.HasSuffix(name, ".tmp")) {
		return true
	}
	for _, owner := range []string{"foundation", "account", "library", "players"} {
		for _, suffix := range []string{".db", ".db-wal", ".db-shm"} {
			if name == owner+suffix {
				return true
			}
		}
	}
	return false
}

func savePreparation(ctx context.Context, root string, report Preparation) error {
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(root, ".preparation-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, writeErr := file.Write(raw)
	if err := errors.Join(writeErr, file.Sync(), file.Close(), ctx.Err()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(root, "preparation.json"))
}
