package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// RestoreMarker is written into a plain backup, which has no master key. Its presence lets
// the restored installation create a new key while nothing is sealed.
const RestoreMarker = "restored-from-plain-backup"

// BackupOptions chooses what a backup copy keeps. Sign-ins and browser sessions are
// always cleared; alert channel addresses and tokens, and connected services' addresses and
// keys, stay only in an encrypted backup.
type BackupOptions struct {
	KeepAlerts     bool
	StudioMediaDir string // Empty when the deployment excludes Studio files.
}

// Backup writes a consistent copy of every open database into dir, at its path relative to
// the data directory, plus the layout file that names them, and scrubs the copies. It
// returns the relative paths written. dir must be outside the data directory's live files.
func (r *Runtime) Backup(ctx context.Context, dir string, opts BackupOptions) ([]string, error) {
	var written []string
	for _, db := range r.databases() {
		rel, err := r.copyDatabase(ctx, db, dir, opts)
		if err != nil {
			return nil, err
		}
		written = append(written, rel)
	}
	if !opts.KeepAlerts {
		if err := os.WriteFile(filepath.Join(dir, RestoreMarker), []byte("This data folder was restored from a plain Kit & Bard backup without its master key.\n"), 0o600); err != nil {
			return nil, err
		}
		written = append(written, RestoreMarker)
	}
	for _, name := range []string{"active-layout.json", "local-layout.json"} {
		raw, err := os.ReadFile(filepath.Join(r.root, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			return nil, err
		}
		written = append(written, name)
	}
	return written, nil
}

// copyDatabase writes one scrubbed copy and returns its slash-separated relative path.
func (r *Runtime) copyDatabase(ctx context.Context, db *database, dir string, opts BackupOptions) (string, error) {
	rel, err := filepath.Rel(r.root, db.path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", errors.New("database outside the data directory")
	}
	target := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", err
	}
	if _, err := db.write.ExecContext(ctx, mustSQL("sql/backup.sql"), target); err != nil {
		return "", fmt.Errorf("copy %s: %w", filepath.ToSlash(rel), err)
	}
	var originals string
	if r.Studio != nil && db == r.Studio.tenant && opts.StudioMediaDir != "" {
		originals = filepath.Join(dir, "studio-media")
	}
	if err := scrubCopy(ctx, target, opts, originals); err != nil {
		return "", fmt.Errorf("scrub %s: %w", filepath.ToSlash(rel), err)
	}
	return filepath.ToSlash(rel), nil
}

// databases lists each open database once: the combined layout shares one store.
func (r *Runtime) databases() []*database {
	var all []*database
	add := func(db *database) {
		for _, seen := range all {
			if seen == db {
				return
			}
		}
		if db != nil {
			all = append(all, db)
		}
	}
	for _, store := range []*Store{r.Foundation, r.Account, r.Library, r.Players, r.Studio} {
		if store != nil {
			add(store.catalog)
			add(store.tenant)
		}
	}
	return all
}

// scrubCopy clears the secrets a copy must not carry, then vacuums it so the cleared bytes
// do not survive in free pages.
func scrubCopy(ctx context.Context, path string, opts BackupOptions, originals string) error {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	u.RawQuery = url.Values{"_pragma": {"journal_mode(DELETE)", "busy_timeout(5000)"}}.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	err = scrubTables(ctx, db, opts)
	if err == nil && originals != "" {
		err = copyStudioFiles(ctx, db, opts.StudioMediaDir, originals)
	}
	if err == nil {
		_, err = db.ExecContext(ctx, mustSQL("sql/vacuum.sql"))
	}
	return errors.Join(err, db.Close())
}

func scrubTables(ctx context.Context, db *sql.DB, opts BackupOptions) error {
	tables, err := backupTables(ctx, db)
	if err != nil {
		return err
	}
	scrubs := map[string]string{"checkin_settings": "sql/scrub-consent.sql", "yoto_accounts": "sql/scrub-grants.sql", "sessions": "sql/scrub-sessions.sql"}
	if !opts.KeepAlerts {
		scrubs["notify_channels"] = "sql/scrub-alerts.sql"
		scrubs["connected_services"] = "sql/scrub-services.sql"
	}
	for _, table := range tables {
		if file, ok := scrubs[table]; ok {
			if _, err := db.ExecContext(ctx, mustSQL(file)); err != nil {
				return err
			}
		}
	}
	return nil
}

func backupTables(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, mustSQL("sql/backup-tables.sql"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}
