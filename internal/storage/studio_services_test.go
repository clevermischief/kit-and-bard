package storage

import (
	"bytes"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"kitandbard/internal/modules"
	"kitandbard/internal/services"
)

func serviceRow(name string) services.Stored {
	return services.Stored{Connection: services.Connection{Name: name, Host: "audio.example:7461", Features: []string{"covers", "listeners"},
		Grants: []string{"catalog", "files"}, Reports: true, LastStatus: services.StatusOK, LastAt: 1800000000000}, Sealed: []byte("sealed-address-and-key")}
}

// Connected services are Studio's: a Studio-only install keeps them, with no player
// database beside it.
func TestConnectedServicesInAStudioOnlyStore(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx := t.Context()
	if list, err := s.ConnectedServices(ctx); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	id, err := s.CreateConnectedService(ctx, serviceRow("Shelf"))
	want := serviceRow("Shelf")
	want.ID, want.LastOKAt = 1, want.LastAt
	sameService(t, s, id, err, want)
	// A failed check keeps the last good time and the features; a good one replaces both.
	want.LastStatus, want.LastAt = services.FailKey, 1800000060000
	sameService(t, s, id, s.RecordServiceCheck(ctx, id, services.Check{Status: services.FailKey, At: 1800000060000, Features: []string{"ignored"}}), want)
	want.LastStatus, want.LastAt, want.LastOKAt, want.Features = services.StatusOK, 1800000120000, 1800000120000, []string{}
	want.Grants, want.Reports = []string{"catalog"}, false
	sameService(t, s, id, s.RecordServiceCheck(ctx, id, services.Check{Status: services.StatusOK, At: 1800000120000, Features: []string{}, Grants: []string{"catalog"}}), want)
	for _, err := range []error{s.RecordServiceCheck(ctx, 9, services.Check{Status: services.StatusOK}), s.RecordServiceCheck(ctx, 9, services.Check{Status: services.FailKey}),
		s.DeleteConnectedService(ctx, 9), second(s.ConnectedService(ctx, 9))} {
		if !errors.Is(err, services.ErrNotFound) {
			t.Fatal(err)
		}
	}
	if err := s.DeleteConnectedService(ctx, id); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ConnectedServices(ctx); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}

// sameService fails unless a change worked and the connection now reads exactly as wanted.
func sameService(t *testing.T, s *Store, id int64, changed error, want services.Stored) {
	t.Helper()
	got, err := s.ConnectedService(t.Context(), id)
	if changed != nil || err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v %v\n got %+v\nwant %+v", changed, err, got, want)
	}
}

func second[T any](_ T, err error) error { return err }

func TestConnectedServicesStopAtTheLimitAndRefuseBadRows(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Both).Studio // the combined layout keeps them in studio.db too
	ctx := t.Context()
	for i := range services.MaxConnections {
		if _, err := s.CreateConnectedService(ctx, serviceRow("Shelf")); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := s.CreateConnectedService(ctx, serviceRow("One too many")); !errors.Is(err, services.ErrTooMany) {
		t.Fatal(err)
	}
	list, err := s.ConnectedServices(ctx)
	if err != nil || len(list) != services.MaxConnections || list[0].ID != 1 || list[7].ID != 8 {
		t.Fatal(len(list), err)
	}
	if err := s.DeleteConnectedService(ctx, 4); err != nil {
		t.Fatal(err)
	}
	for name, row := range map[string]services.Stored{"no name": serviceRow(""), "no key": {Connection: serviceRow("x").Connection},
		"no host": {Connection: services.Connection{Name: "x", LastStatus: services.StatusOK}, Sealed: []byte("s")}} {
		if _, err := s.CreateConnectedService(ctx, row); err == nil {
			t.Fatal("stored a connection with", name)
		}
	}
}

// TestConnectedServicesMigrationKeepsStudioData upgrades a schema 8 store with data in it.
func TestConnectedServicesMigrationKeepsStudioData(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	db, err := openDatabase(t.Context(), filepath.Join(root, "studio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.close(t.Context()) }()
	steps, err := loadMigrations("studio")
	if err != nil || len(steps) < 9 {
		t.Fatal(len(steps), err)
	}
	backups := filepath.Join(root, "backups")
	if err := migrate(t.Context(), db.write, steps[:8], backups, "studio"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.write.ExecContext(t.Context(), `INSERT INTO studio_media (kind, name, content_type, bytes, sha256, created_at, used_at)
		VALUES ('audio', 'song.mp3', 'audio/mpeg', 42, ?, 1, 2)`, string(bytes.Repeat([]byte("a"), 64))); err != nil {
		t.Fatal(err)
	}
	if _, err := db.write.ExecContext(t.Context(), `SELECT count(*) FROM connected_services`); err == nil {
		t.Fatal("schema 8 already had connected services")
	}
	if err := migrate(t.Context(), db.write, steps[:9], backups, "studio"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, db.write, 9)
	var files, connections int
	if err := db.write.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM studio_media), (SELECT count(*) FROM connected_services)`).Scan(&files, &connections); err != nil || files != 1 || connections != 0 {
		t.Fatal(files, connections, err)
	}
	if _, err := db.write.ExecContext(t.Context(), `INSERT INTO connected_services (name, host, features, secret, last_status, last_at, last_ok_at, created_at)
		VALUES ('Shelf', 'audio.example', 'not json', X'00', 'ok', 1, 1, 1)`); err == nil {
		t.Fatal("features that are not JSON were stored")
	}
}
