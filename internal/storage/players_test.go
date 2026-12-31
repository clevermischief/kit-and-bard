package storage

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"kitandbard/internal/players"
	"kitandbard/internal/storage/tenantdb"
)

func savedPlayer(id string) players.Record {
	battery, volume, charging := int64(0), int64(25), false
	return players.Record{ID: id, Name: "Original " + id, Model: "minie", Active: true,
		LastCardID: "invented-card", Battery: &battery, Volume: &volume, Charging: &charging, ObservedAt: 1234}
}

func TestPlayerMigrationPreservesVersionTwoData(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:2], backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccount(t.Context(), tenantdb.SaveAccountParams{RefreshCipher: []byte("invented-encrypted-value"), ClientID: "self-hoster", RedirectUri: "https://example.test/yoto/callback"}); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backupDir, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, len(steps))
	account, err := s.Account(t.Context())
	if err != nil || account.ClientID != "self-hoster" || string(account.RefreshCipher) != "invented-encrypted-value" {
		t.Fatal("player migration lost account data")
	}
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || collection.Revision != 0 || len(collection.Players) != 0 {
		t.Fatal("player migration did not initialize an empty collection")
	}
}

func TestPlayerSnapshotsKeepPreferencesAndRejectStaleChanges(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	records := []players.Record{savedPlayer("a"), savedPlayer("b")}
	if err := s.SavePlayerSnapshots(t.Context(), records); err != nil {
		t.Fatal(err)
	}
	change := players.Change{Revision: 1, Players: []players.Preference{{ID: "b", Alias: " Local B "}, {ID: "a", Alias: "Local A", Hidden: true}}}
	collection, err := s.PutPlayerPreferences(t.Context(), change)
	if err != nil || collection.Revision != 2 || collection.Players[0].ID != "b" || collection.Players[0].Alias != "Local B" {
		t.Fatalf("preference update: %+v %v", collection, err)
	}
	if _, err := s.PutPlayerPreferences(t.Context(), change); !errors.Is(err, players.ErrConflict) {
		t.Fatal("stale tab overwrote preferences")
	}
	assertInvalidPreferenceReplacements(t, s)
	newBattery := int64(55)
	records[0].Battery, records[0].Alias, records[0].Hidden = &newBattery, "collector must not change this", false
	if err := s.SavePlayerSnapshots(t.Context(), records); err != nil {
		t.Fatal(err)
	}
	collection, err = s.LoadPlayers(t.Context())
	if err != nil || collection.Revision != 2 {
		t.Fatal("snapshot-only update changed the preference revision")
	}
	a := collection.Players[1]
	if !a.Hidden || a.Alias != "Local A" || *a.Battery != 55 || a.Charging == nil || *a.Charging {
		t.Fatal("collector overwrote preferences or lost nullable readings")
	}
	assertSnapshotWriteRollback(t, s, records)
}

func assertInvalidPreferenceReplacements(t *testing.T, s *Store) {
	t.Helper()
	for _, invalid := range []players.Change{
		{Revision: 2, Players: []players.Preference{{ID: "a"}, {ID: "a"}}},
		{Revision: 2, Players: []players.Preference{{ID: "a"}, {ID: "outside"}}},
		{Revision: 2, Players: []players.Preference{{ID: "a", Alias: "bad\x00alias"}, {ID: "b"}}},
	} {
		if _, err := s.PutPlayerPreferences(t.Context(), invalid); !errors.Is(err, players.ErrInvalid) {
			t.Fatal("invalid replacement changed preferences")
		}
	}
}

func assertSnapshotWriteRollback(t *testing.T, s *Store, records []players.Record) {
	t.Helper()
	invalidBattery := int64(101)
	records[0].Battery = &invalidBattery
	if err := s.SavePlayerSnapshots(t.Context(), records[:1]); err == nil {
		t.Fatal("invalid historical reading was committed")
	}
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || collection.Revision != 2 || !collection.Players[0].Active || *collection.Players[1].Battery != 55 {
		t.Fatal("failed snapshot transaction changed membership or readings")
	}
}

func TestReturningPlayersKeepAliasesAndMembershipAdvancesRevision(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Alias: "Shelf", Hidden: true}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlayerSnapshots(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || collection.Revision != 4 || collection.Players[0].Alias != "Shelf" || !collection.Players[0].Hidden {
		t.Fatal("returning player lost its preferences")
	}
}

func TestConcurrentPreferenceSavesHaveOneWinner(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for _, alias := range []string{"First", "Second"} {
		workers.Go(func() {
			_, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Alias: alias}}})
			results <- err
		})
	}
	workers.Wait()
	var successes, conflicts int
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			successes++
		case errors.Is(err, players.ErrConflict):
			conflicts++
		default:
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent saves = %d successes, %d conflicts", successes, conflicts)
	}
}
