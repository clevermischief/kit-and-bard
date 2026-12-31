package storage

import (
	"path/filepath"
	"testing"

	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func TestRecordingMigrationPreservesSchemaTwelveHistory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:12], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"players_v3.sql", "history_v12.sql"} {
		if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, file)); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	collection, err := s.LoadPlayers(t.Context())
	if err != nil || len(collection.Players) != 1 || collection.Players[0].HistoryPaused || collection.Players[0].HistoryRevision != 0 {
		t.Fatal(collection, err)
	}
	heads, err := s.HistoryHeads(t.Context())
	if err != nil || len(heads) != 1 || heads[0].ID != "old" || heads[0].EndedAt != 2000 {
		t.Fatal("migration 19 kept the gap row", heads, err)
	}
}

func setRecordingPause(t *testing.T, s *Store, paused *bool) players.Record {
	t.Helper()
	current, err := s.LoadPlayers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: current.Revision, Players: []players.Preference{{ID: "a", HistoryPaused: paused}}})
	if err != nil {
		t.Fatal(err)
	}
	return updated.Players[0]
}

func TestRecordingWriteRevisionRejectsPausedAndOldBufferedRows(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	old := history.Entry{ID: "old", PlayerID: "a", StartedAt: 1000, EndedAt: 2000}
	if err := s.SaveHistory(t.Context(), []history.Entry{old}, 0); err != nil {
		t.Fatal(err)
	}
	paused := true
	p := setRecordingPause(t, s, &paused)
	if !p.HistoryPaused || p.HistoryRevision != 1 {
		t.Fatal(p)
	}
	old.EndedAt = 9000
	if err := s.SaveHistory(t.Context(), []history.Entry{old}, 0); err != nil {
		t.Fatal(err)
	}
	assertRecordingPreservedRows(t, s)
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	p = setRecordingPause(t, s, nil) // Older clients preserve the setting.
	if !p.HistoryPaused || p.HistoryRevision != 1 {
		t.Fatal(p)
	}
	paused = false
	p = setRecordingPause(t, s, &paused)
	if p.HistoryPaused || p.HistoryRevision != 2 {
		t.Fatal(p)
	}
	if err := s.SaveHistory(t.Context(), []history.Entry{old}, 0); err != nil {
		t.Fatal(err)
	}
	assertRecordingPreservedRows(t, s)
	assertFreshRecordingAccepted(t, s, p.HistoryRevision)
}

func assertFreshRecordingAccepted(t *testing.T, s *Store, revision int64) {
	t.Helper()
	fresh := history.Entry{ID: "fresh", PlayerID: "a", StartedAt: 10000, EndedAt: 11000, RecordingRevision: revision}
	if err := s.SaveHistory(t.Context(), []history.Entry{fresh}, 0); err != nil {
		t.Fatal(err)
	}
	page, err := reportReader(s).History(t.Context(), history.Filter{From: 10000, To: 12000})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].ID != "fresh" {
		t.Fatal(page, err)
	}
}

func assertRecordingPreservedRows(t *testing.T, s *Store) {
	t.Helper()
	page, err := reportReader(s).History(t.Context(), history.Filter{From: 1000, To: 10000})
	if err != nil || len(page.Entries) != 1 {
		t.Fatal(page, err)
	}
	if e := page.Entries[0]; e.EndedAt != 2000 {
		t.Fatal(e)
	}
}
