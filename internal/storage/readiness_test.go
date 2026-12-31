package storage

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestReadinessChecksBothWritersWithoutChangingSettings(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.PutSetting(t.Context(), "theme", json.RawMessage(`"dark"`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, db := range []*database{s.catalog, s.tenant} {
		if _, err := db.write.ExecContext(t.Context(), testSQL(t, "query-only.sql")); err != nil {
			t.Fatal(err)
		}
		checkErr := s.Check(t.Context())
		if _, err := db.write.ExecContext(t.Context(), testSQL(t, "query-write.sql")); err != nil {
			t.Fatal(err)
		}
		if checkErr == nil {
			t.Fatal("read-only writer reported ready")
		}
	}
	if err := s.Check(t.Context()); err != nil {
		t.Fatal("restored writer still unready")
	}
	value, found, err := s.Setting(t.Context(), "theme")
	if err != nil || !found || string(value) != `"dark"` {
		t.Fatal("readiness changed settings")
	}
	assertPoolPragmas(t, s.catalog.write)
	assertPoolPragmas(t, s.tenant.write)
}

func TestReadinessDoesNotWaitThroughExternalWriterContention(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := openTestStore(t, root)
	other, err := openPool(t.Context(), filepath.Join(root, "tenants", "default.db"), false, newFailureLog("default.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	tx, err := other.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	start := time.Now()
	if err := s.Check(ctx); err == nil {
		t.Fatal("contended writer reported ready")
	}
	if time.Since(start) >= time.Second {
		t.Fatal("readiness used the normal five-second SQLite busy wait")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(t.Context()); err != nil {
		t.Fatal("readiness did not recover after contention")
	}
	assertPoolPragmas(t, s.tenant.write)
}

func TestReadinessHonorsCancellationAndDoesNotReopenClosedStorage(t *testing.T) {
	t.Parallel()
	s, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	checkErr := s.Check(ctx)
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if checkErr == nil {
		t.Fatal("canceled readiness succeeded")
	}
	if err := s.Check(t.Context()); err == nil {
		t.Fatal("closed store reported ready")
	}
}

func TestReadinessOnFullVolume(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	probe := func(free int64, known bool) error {
		return s.tenant.check(t.Context(), len(steps), func(dir string) (int64, bool) {
			if dir != filepath.Dir(s.tenant.path) {
				t.Fatal("checked wrong volume")
			}
			return free, known
		})
	}
	if probe(0, true) == nil {
		t.Fatal("full volume reported ready")
	}
	if err := probe(4096, true); err != nil {
		t.Fatal("space restored", err)
	}
	if err := probe(0, false); err != nil {
		t.Fatal("unsupported free-space probe blocked SQLite checks", err)
	}
}
