package storage

import (
	"context"
	"database/sql/driver"
	"fmt"
	"path/filepath"
	"time"

	"kitandbard/internal/diskspace"
)

// Check verifies the selected store, or both combined databases, can read the expected
// schema and acquire a write transaction. It rolls back without changing any settings, tokens or schema.
func (s *Store) Check(ctx context.Context) error {
	if s.owner != "" {
		steps, err := loadMigrations(s.owner)
		if err != nil {
			return err
		}
		if err := s.tenant.check(ctx, len(steps), diskspace.Available); err != nil {
			s.logFailure(ctx, "check", s.owner, err)
			return fmt.Errorf("%s database unavailable: %w", s.owner, err)
		}
		return nil
	}
	for _, item := range []struct {
		kind string
		db   *database
	}{{"catalog", s.catalog}, {"tenant", s.tenant}} {
		steps, err := loadMigrations(item.kind)
		if err != nil {
			return err
		}
		if err := item.db.check(ctx, len(steps), diskspace.Available); err != nil {
			s.logFailure(ctx, "check", item.kind, err)
			return fmt.Errorf("%s database unavailable: %w", item.kind, err)
		}
	}
	return nil
}

func (d *database) check(ctx context.Context, expected int, available func(string) (int64, bool)) error {
	// BEGIN IMMEDIATE can succeed on a full disk without growing the WAL.
	if err := ctx.Err(); err != nil {
		return err
	}
	if free, known := available(filepath.Dir(d.path)); known && free <= 0 {
		return fmt.Errorf("no space available on database volume")
	}
	var version int
	if err := d.read.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&version); err != nil {
		return err
	}
	if version != expected {
		return fmt.Errorf("unsupported schema version")
	}
	conn, err := d.write.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	// Probes fail immediately on another process's writer lock instead of
	// occupying SQLite's normal five-second busy wait. Only this checked-out
	// connection changes temporarily; application writes cannot use it meanwhile.
	if _, err := conn.ExecContext(ctx, mustSQL("sql/probe-busy.sql")); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		if _, err := conn.ExecContext(cleanup, mustSQL("sql/busy-default.sql")); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	tx, err := conn.BeginTx(ctx, nil) // BEGIN IMMEDIATE tests writer availability.
	if err != nil {
		return err
	}
	return tx.Rollback()
}
