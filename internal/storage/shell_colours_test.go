package storage

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"kitandbard/internal/players"
)

func TestShellColourMigrationPreservesVersionFourPreferencesAndTitles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:4], backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "players_v4.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, len(steps))
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || collection.Revision != 7 || len(collection.Players) != 1 {
		t.Fatal("migration lost collection")
	}
	assertVersionFourPlayerAfterColourMigration(t, collection.Players[0])
	titles, err := s.LoadCardTitles(t.Context())
	if err != nil || len(titles) != 1 || titles[0].Name != "Invented story" {
		t.Fatal("migration lost titles")
	}
}

func assertVersionFourPlayerAfterColourMigration(t *testing.T, p players.Record) {
	t.Helper()
	if p.ShellColour != "white" || p.Alias != "Reading nook" || !p.Hidden || p.LastCardVersion != "v1" || p.Battery == nil || *p.Battery != 0 {
		t.Fatal("migration changed existing preferences or history")
	}
}

func TestWhiteDefaultMigrationPreservesExplicitColour(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:5], backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []string{"players_v4.sql", "players_v5_colours.sql"} {
		if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, fixture)); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || collection.Players[0].ShellColour != "purple" || collection.Revision != 7 {
		t.Fatal("white default replaced an explicit household preference")
	}
}

func TestShellColoursSurviveSnapshotsOmittedFieldsAndReopen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, closeStore := colourStore(t, root)
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	initial, err := s.LoadPlayers(t.Context())
	if err != nil || initial.Players[0].ShellColour != "white" {
		t.Fatal("new player did not default to white")
	}
	colour := "purple"
	change := players.Change{Revision: 1, Players: []players.Preference{{ID: "a", ShellColour: &colour}}}
	if _, err := s.PutPlayerPreferences(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPlayerPreferences(t.Context(), change); !errors.Is(err, players.ErrConflict) {
		t.Fatal("stale colour save was accepted")
	}
	for _, invalid := range []string{"Purple", "#ffffff", "url(https://evil.test)", "unknown"} {
		change.Revision, change.Players[0].ShellColour = 2, &invalid
		if _, err := s.PutPlayerPreferences(t.Context(), change); !errors.Is(err, players.ErrInvalid) {
			t.Fatal("invalid palette value accepted")
		}
	}
	collector := savedPlayer("a")
	collector.ShellColour = "red"
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{collector}); err != nil {
		t.Fatal(err)
	}
	change.Players[0].ShellColour = nil // Older clients preserve the stored colour.
	if _, err := s.PutPlayerPreferences(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	closeStore()
	reopened := openTestStore(t, root)
	collection, err := reopened.LoadPlayers(t.Context())
	if err != nil || collection.Revision != 3 || collection.Players[0].ShellColour != "purple" {
		t.Fatal("saved colour was overwritten or lost on restart")
	}
	defaultColour := ""
	change.Revision, change.Players[0].ShellColour = 3, &defaultColour
	collection, err = reopened.PutPlayerPreferences(t.Context(), change)
	if err != nil || collection.Players[0].ShellColour != "white" {
		t.Fatal("default white colour could not be restored")
	}
}

func colourStore(t *testing.T, root string) (*Store, func()) {
	t.Helper()
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	closeStore := func() {
		once.Do(func() {
			if err := s.Close(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(closeStore)
	return s, closeStore
}
