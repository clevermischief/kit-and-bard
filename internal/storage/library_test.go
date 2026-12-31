package storage

import (
	"context"
	"path/filepath"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func TestLibraryMigrationPreservesVersionSixHousehold(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:6], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "players_v4.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, len(steps))
	players, err := s.LoadPlayers(t.Context())
	if err != nil || len(players.Players) != 1 || players.Revision != 7 || players.Players[0].Alias != "Reading nook" {
		t.Fatal("migration changed household")
	}
	initial, err := s.LoadLibrary(t.Context())
	if err != nil || initial.Cards == nil || len(initial.Cards) != 0 || initial.SyncedAt != 0 {
		t.Fatal("new library invented data")
	}
}

func TestLibraryAtomicReplacementValidationAndRestart(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, closeStore := colourStore(t, root)
	zero := int64(0)
	snapshot := library.Snapshot{SyncedAt: 1800000000000, Cards: []yoto.LibraryCard{{ID: "CardA", Title: "Forest", Kind: "official", Duration: &zero}}}
	if err := s.SaveLibrary(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	bad := snapshot
	bad.Cards = []yoto.LibraryCard{snapshot.Cards[0], snapshot.Cards[0]}
	if err := s.SaveLibrary(t.Context(), bad); err == nil {
		t.Fatal("duplicate snapshot accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.SaveLibrary(ctx, library.Snapshot{SyncedAt: 1}); err == nil {
		t.Fatal("canceled sync accepted")
	}
	closeStore()
	s = openTestStore(t, root)
	loaded, err := s.LoadLibrary(t.Context())
	if err != nil || len(loaded.Cards) != 1 || loaded.Cards[0].AddedAt == nil || *loaded.Cards[0].AddedAt != snapshot.SyncedAt || loaded.Cards[0].Duration == nil || *loaded.Cards[0].Duration != 0 || loaded.SyncedAt != snapshot.SyncedAt {
		t.Fatal("cached dates or zero duration lost")
	}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 1800000001000}); err != nil {
		t.Fatal(err)
	}
	loaded, err = s.LoadLibrary(t.Context())
	if err != nil || len(loaded.Cards) != 0 || loaded.SyncedAt != 1800000001000 {
		t.Fatal("empty successful sync did not remove old membership")
	}
}
