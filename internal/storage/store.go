package storage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

// Store implements persistence capabilities over one owner database or the
// transitional combined household layout. Runtime owns application lifetimes;
// callers of the combined Open stop request handlers before closing it.
type Store struct {
	catalog         *database
	tenant          *database
	libraryGate     chan struct{}
	librarySyncGate chan struct{}
	owner           string // Empty for the transitional combined layout.
	logger          *slog.Logger
}

// SetLogger attaches an optional structured logger used to record storage failures
// correlated with the caller's request_id when present on ctx.
func (s *Store) SetLogger(logger *slog.Logger) {
	if s == nil {
		return
	}
	s.logger = logger
	for _, db := range []*database{s.catalog, s.tenant} {
		if db != nil {
			db.failures.logger.Store(logger)
		}
	}
}

func (s *Store) logFailure(ctx context.Context, op, store string, err error) {
	if s == nil || s.logger == nil || err == nil {
		return
	}
	s.logger.WarnContext(ctx, "storage operation failed", "op", op, "store", store, "error", err)
}

// Open initializes and migrates both databases before exposing them to callers.
// The root directory belongs to this instance; do not share it between processes.
func Open(ctx context.Context, root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("storage directory is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := requireCombinedLayout(ctx, root); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, "tenants"), 0o700); err != nil {
		return nil, err
	}
	catalog, err := openMigrated(ctx, root, "catalog", filepath.Join(root, "catalog.db"))
	if err != nil {
		return nil, err
	}
	tenant, err := openMigrated(ctx, root, "tenant", filepath.Join(root, "tenants", "default.db"))
	if err != nil {
		return nil, errors.Join(err, catalog.close(ctx))
	}
	return &Store{catalog: catalog, tenant: tenant, libraryGate: make(chan struct{}, 1)}, nil
}

func openMigrated(ctx context.Context, root, kind, path string) (*database, error) {
	steps, err := loadMigrations(kind)
	if err != nil {
		return nil, err
	}
	db, err := openDatabase(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", kind, err)
	}
	if err := migrate(ctx, db.write, steps, filepath.Join(root, "backups", "pre-migration"), kind); err != nil {
		return nil, errors.Join(fmt.Errorf("migrate %s: %w", kind, err), db.close(ctx))
	}
	return db, nil
}

// Close checkpoints WAL files and closes all pools, even when the context expired.
func (s *Store) Close(ctx context.Context) error {
	result := s.tenant.close(ctx)
	if s.catalog != nil {
		result = errors.Join(result, s.catalog.close(ctx))
	}
	return result
}
