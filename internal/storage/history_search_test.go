package storage

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func TestHistorySearchBeforePagingAndReportsWithPrivacy(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a"), savedPlayer("b")}); err != nil {
		t.Fatal(err)
	}
	var entries []history.Entry
	for i := range 205 {
		title := "Unrelated"
		if i < 105 {
			title = "CafÃ© forest"
		}
		entries = append(entries, history.Entry{ID: fmt.Sprintf("e%03d", i), PlayerID: "a",
			ChapterTitle: title, StartedAt: int64(1000 + i), EndedAt: int64(2000 + i)})
	}
	entries = append(entries, history.Entry{ID: "private", PlayerID: "b", TrackTitle: "CafÃ© forest", StartedAt: 1000, EndedAt: 2000})
	if err := s.SaveHistory(t.Context(), entries, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a"}, {ID: "b", Hidden: true}}}); err != nil {
		t.Fatal(err)
	}
	f := history.Filter{From: 1000, To: 3000, Search: "cafe forets"}
	assertHistorySearchPages(t, s, f)
	rows, err := reportReader(s).HistoryReport(t.Context(), f)
	if err != nil || len(rows) != 105 {
		t.Fatal(len(rows), err)
	}
	f.Player = "b"
	page, err := reportReader(s).History(t.Context(), f)
	if err != nil || len(page.Entries) != 0 {
		t.Fatal(page, err)
	}
}

func assertHistorySearchPages(t *testing.T, s *Store, f history.Filter) {
	t.Helper()
	page, err := reportReader(s).History(t.Context(), f)
	if err != nil || len(page.Entries) != 100 || page.Next == "" || page.Entries[0].ID != "e104" {
		t.Fatal(page, err)
	}
	parts := strings.SplitN(page.Next, ":", 2)
	f.CursorTime, err = strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	f.CursorID = parts[1]
	page, err = reportReader(s).History(t.Context(), f)
	if err != nil || len(page.Entries) != 5 || page.Next != "" || page.Entries[4].ID != "e000" {
		t.Fatal(page, err)
	}
}
