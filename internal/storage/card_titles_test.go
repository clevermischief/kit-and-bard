package storage

import (
	"fmt"
	"path/filepath"
	"testing"

	"kitandbard/internal/cards"
	"kitandbard/internal/players"
)

func TestCardTitleMigrationPreservesVersionThreePlayers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:3], backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "players_v3.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, len(steps))
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || len(collection.Players) != 1 || collection.Revision != 7 {
		t.Fatal("migration lost player collection")
	}
	assertPreservedVersionThreePlayer(t, collection.Players[0])
	rows, err := s.LoadCardTitles(t.Context())
	if err != nil || len(rows) != 0 {
		t.Fatal("title cache was not initialized empty")
	}
}

func assertPreservedVersionThreePlayer(t *testing.T, player players.Record) {
	t.Helper()
	if player.Alias != "Reading nook" || !player.Hidden || player.LastCardID != "CardA" || player.LastCardVersion != "" || player.Battery == nil || *player.Battery != 0 {
		t.Fatal("title migration changed existing preferences or readings")
	}
}

func TestCardTitleCacheIsHouseholdOnlyBoundedAndSurvivesReopen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= cards.CacheLimit; i++ {
		if err := s.SaveCardTitle(t.Context(), cards.Title{ID: fmt.Sprintf("Card%04d", i), Name: "Invented private title", Version: "v1", FetchedAt: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	reopened := openTestStore(t, root)
	rows, err := reopened.LoadCardTitles(t.Context())
	if err != nil || len(rows) != cards.CacheLimit || rows[0].ID != "Card0512" || rows[len(rows)-1].ID != "Card0001" {
		t.Fatal("title cache did not prune the oldest row or survive restart")
	}
	if err := reopened.SaveCardTitle(t.Context(), cards.Title{ID: "Card0512", Name: "Updated title", Version: "v2", FetchedAt: 999}); err != nil {
		t.Fatal(err)
	}
	rows, err = reopened.LoadCardTitles(t.Context())
	if err != nil || len(rows) != cards.CacheLimit || rows[0].Name != "Updated title" || rows[0].Version != "v2" {
		t.Fatal("updated title did not replace the cached entry")
	}
	assertVersion(t, reopened.catalog.read, 1) // Personal title observations never migrate the global catalog.
}

func TestCardTitleCacheRejectsInvalidEntries(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	for _, row := range []cards.Title{{ID: "../path", Name: "Bad"}, {ID: "CardA", Name: "bad\x00name"}, {ID: "CardA", Name: "   "}} {
		if err := s.SaveCardTitle(t.Context(), row); err == nil {
			t.Fatal("invalid title cache entry accepted")
		}
	}
}
