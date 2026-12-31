package storage

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func TestHistoryMigrationPreservesVersionTenHousehold(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(t.Context(), s.tenant.write, steps[:10], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"players_v3.sql", "library_v7.sql", "annotations_v9.sql"} {
		if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, file)); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(t.Context(), s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, s.tenant.write, len(steps))
	a, err := s.Annotation(t.Context(), "CardA")
	if err != nil || !a.Pinned || a.Notes != "Saved note" {
		t.Fatal(a, err)
	}
	p, err := s.LoadPlayers(t.Context())
	if err != nil || len(p.Players) != 1 || !p.Players[0].Hidden {
		t.Fatal(p, err)
	}
	h, err := s.HistoryHeads(t.Context())
	if err != nil || len(h) != 0 {
		t.Fatal(h, err)
	}
}

func TestHistoryPagingFiltersPrivacyAndRetention(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a"), savedPlayer("b")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	var entries []history.Entry
	for i := range 103 {
		entries = append(entries, history.Entry{ID: fmt.Sprintf("row-%03d", i), PlayerID: "a", CardID: "CardA", ChapterTitle: "Chapter one", StartedAt: 1000, EndedAt: 2000})
	}
	entries = append(entries, history.Entry{ID: "private", PlayerID: "b", StartedAt: 1000, EndedAt: 1000})
	if err := s.SaveHistory(t.Context(), entries, 0); err != nil {
		t.Fatal(err)
	}
	f := history.Filter{From: 1500, To: 3000, Player: "a"}
	page, err := reportReader(s).History(t.Context(), f)
	if err != nil || len(page.Entries) != 100 || page.Next == "" {
		t.Fatal(len(page.Entries), err)
	}
	if page.Entries[0].CardTitle != "Invented story" || !page.Entries[0].Inspectable {
		t.Fatal(page.Entries[0])
	}
	parts := strings.SplitN(page.Next, ":", 2)
	f.CursorTime, err = strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	f.CursorID = parts[1]
	last, err := reportReader(s).History(t.Context(), f)
	if err != nil || len(last.Entries) != 3 || last.Next != "" {
		t.Fatal(last, err)
	}
	if page.Entries[99].ID == last.Entries[0].ID {
		t.Fatal("duplicate at page boundary")
	}
	assertHistoryPrivacyAndRetention(t, s)
}

func assertHistoryPrivacyAndRetention(t *testing.T, s *Store) {
	t.Helper()
	change := players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Hidden: true}, {ID: "b"}}}
	if _, err := s.PutPlayerPreferences(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	hidden, err := reportReader(s).History(t.Context(), history.Filter{To: 3000, Player: "a"})
	if err != nil || len(hidden.Entries) != 0 {
		t.Fatal("hidden history leaked", hidden, err)
	}
	heads, err := s.HistoryHeads(t.Context())
	if err != nil || len(heads) != 2 {
		t.Fatal("hiding deleted recording", heads, err)
	}
	if err := s.SaveHistory(t.Context(), nil, 1500); err != nil {
		t.Fatal(err)
	}
	visible, err := reportReader(s).History(t.Context(), history.Filter{To: 3000})
	if err != nil || len(visible.Entries) != 0 {
		t.Fatal("retention did not prune", visible, err)
	}
}

func TestHistoryBatchRollsBackAsAWhole(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	valid := history.Entry{ID: "valid", PlayerID: "a", CardID: "CardA", StartedAt: 1000, EndedAt: 2000}
	invalid := valid
	invalid.ID = "bad"
	invalid.EndedAt = 1
	if err := s.SaveHistory(t.Context(), []history.Entry{valid, invalid}, 0); err == nil {
		t.Fatal("invalid batch saved")
	}
	rows, err := s.HistoryHeads(t.Context())
	if err != nil || len(rows) != 0 {
		t.Fatal("partial transaction committed", rows, err)
	}
	if err := s.SaveHistory(t.Context(), []history.Entry{valid}, 0); err != nil {
		t.Fatal(err)
	}
	page, err := reportReader(s).History(t.Context(), history.Filter{From: 1000, To: 4000})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].ID != "valid" {
		t.Fatal(page, err)
	}
}
