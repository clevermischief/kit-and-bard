package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"kitandbard/internal/storage/tenantdb"
)

func openTestStore(t *testing.T, root string) *Store {
	t.Helper()
	seedMigrated(t, root)
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return s
}

func testSQL(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestSettingsPersistAndStayInHousehold(t *testing.T) {
	t.Parallel()
	// Include URI-special characters so a data path cannot inject DSN options.
	root := filepath.Join(t.TempDir(), "household #1 & family")
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	key := "timezone'; DROP TABLE settings; --"
	if err := s.PutSetting(t.Context(), key, json.RawMessage(`"Europe/Berlin"`)); err != nil {
		t.Fatal(err)
	}
	if _, err := tenantdb.New(s.catalog.read).GetSetting(t.Context(), tenantdb.GetSettingParams{TenantID: "default", Key: key}); err == nil {
		t.Error("household settings unexpectedly exist in catalog")
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	s = openTestStore(t, root)
	value, found, err := s.Setting(t.Context(), key)
	if err != nil || !found || string(value) != `"Europe/Berlin"` {
		t.Fatalf("reopened setting: %s, %v, %v", value, found, err)
	}
	if err := s.PutSetting(t.Context(), key, json.RawMessage(`"UTC"`)); err != nil {
		t.Fatal(err)
	}
	value, _, err = s.Setting(t.Context(), key)
	if err != nil || string(value) != `"UTC"` {
		t.Fatalf("updated setting: %s, %v", value, err)
	}
	if err := s.DeleteSetting(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.Setting(t.Context(), key); err != nil || found {
		t.Fatalf("deleted setting: found=%v, err=%v", found, err)
	}
	if err := s.DeleteSetting(t.Context(), key); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsRejectInvalidInputAndCancellation(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	for _, input := range []struct{ key, value string }{{"", `1`}, {"x", `{"broken"`}} {
		if err := s.PutSetting(t.Context(), input.key, json.RawMessage(input.value)); err == nil {
			t.Error("invalid setting accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.PutSetting(ctx, "cancelled", json.RawMessage(`true`)); err == nil {
		t.Error("cancelled write accepted")
	}
	if _, found, err := s.Setting(t.Context(), "cancelled"); err != nil || found {
		t.Fatalf("cancelled write persisted: found=%v err=%v", found, err)
	}
	if _, err := Open(t.Context(), ""); err == nil {
		t.Error("empty data directory accepted")
	}
}

func TestEveryConnectionHasPragmasAndReadersCannotWrite(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	for _, pool := range []*sql.DB{s.catalog.read, s.catalog.write, s.tenant.read, s.tenant.write} {
		assertPoolPragmas(t, pool)
	}

	if err := tenantdb.New(s.tenant.read).PutSetting(t.Context(), tenantdb.PutSettingParams{
		TenantID: "default", Key: "readonly", Value: "true",
	}); err == nil {
		t.Error("reader accepted a write")
	}
	if err := tenantdb.New(s.tenant.write).PutSetting(t.Context(), tenantdb.PutSettingParams{
		TenantID: "other-household", Key: "cross-tenant", Value: "true",
	}); err == nil {
		t.Error("Community database accepted a different household")
	}
}

func TestConcurrentSettings(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Go(func() {
			for j := 0; j < 8; j++ {
				if err := s.PutSetting(t.Context(), "shared", json.RawMessage(`{"theme":"dark"}`)); err != nil {
					t.Error(err)
				}
				if _, found, err := s.Setting(t.Context(), "shared"); err != nil || !found {
					t.Errorf("concurrent read: found=%v err=%v", found, err)
				}
			}
		})
	}
	wg.Wait()
}

func assertPoolPragmas(t *testing.T, pool *sql.DB) {
	t.Helper()
	var conns []*sql.Conn
	for i := 0; i < pool.Stats().MaxOpenConnections; i++ {
		conn, err := pool.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
		var journal string
		var synchronous, busy, foreign, temp int
		err = conn.QueryRowContext(t.Context(), testSQL(t, "pragmas.sql")).Scan(
			&journal, &synchronous, &busy, &foreign, &temp,
		)
		if err != nil || journal != "wal" || synchronous != 1 || busy != 5000 || foreign != 1 || temp != 2 {
			t.Errorf("pragmas: %s %d %d %d %d: %v", journal, synchronous, busy, foreign, temp, err)
		}
	}
	for _, conn := range conns {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}
}
