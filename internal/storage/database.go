// Package storage owns Community combined and owner SQLite persistence.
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

	_ "modernc.org/sqlite" // Registers the pure-Go database/sql driver.
)

// database has one serialized writer and up to four independent readers.
type database struct {
	read     *sql.DB
	write    *sql.DB
	path     string // the file, for backups
	failures *failureLog
}

func openDatabase(ctx context.Context, path string) (*database, error) {
	// Pre-create with private permissions rather than relying on the driver's defaults.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create database: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	failures := newFailureLog(path)
	writer, err := openPool(ctx, path, false, failures)
	if err != nil {
		return nil, err
	}
	reader, err := openPool(ctx, path, true, failures)
	if err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	return &database{read: reader, write: writer, path: path, failures: failures}, nil
}

func openPool(ctx context.Context, path string, readOnly bool, failures *failureLog) (*sql.DB, error) {
	db, err := openTraced(databaseURI(path, readOnly), failures)
	if err != nil {
		return nil, fmt.Errorf("open SQLite: %w", err)
	}
	limit := 1
	if readOnly {
		limit = 4
	}
	db.SetMaxOpenConns(limit)
	db.SetMaxIdleConns(limit)
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("connect SQLite: %w", err), db.Close())
	}
	return db, nil
}

func databaseURI(path string, readOnly bool) string {
	path = filepath.ToSlash(path)
	// A Windows drive letter needs a leading slash in a file URI.
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	q := url.Values{}
	for _, pragma := range []string{
		"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(NORMAL)",
		"foreign_keys(ON)", "temp_store(MEMORY)",
	} {
		q.Add("_pragma", pragma)
	}
	if readOnly {
		q.Set("mode", "ro")
		q.Add("_pragma", "query_only(ON)")
	} else {
		q.Set("_txlock", "immediate")
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func (d *database) close(ctx context.Context) error {
	// Close readers first so local readers cannot hold the final checkpoint open.
	readErr := d.read.Close()
	_, checkpointErr := d.write.ExecContext(ctx, mustSQL("sql/checkpoint.sql"))
	return errors.Join(readErr, checkpointErr, d.write.Close())
}
