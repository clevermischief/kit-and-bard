package history

import (
	"slices"
	"testing"
	"time"
)

func TestSourceTotalsUseOnePlayerDefaultForUnattributedPlays(t *testing.T) {
	var entries []Entry
	for i, source := range []string{"", "remote_unknown", "remote_observed", "physical", "kit_and_bard"} {
		at := int64(i+1) * SessionGap.Milliseconds() * 2
		entries = append(entries, Entry{PlayerID: "p", CardID: "card", Source: source, StartedAt: at, EndedAt: at + 1000})
	}
	got := SourceTotals(entries, Filter{To: entries[len(entries)-1].EndedAt})
	want := []SourceTotal{{"physical", 1, 1000}, {"kit_and_bard", 1, 1000}, {"player_assumed", 3, 3000}}
	if !slices.Equal(got, want) {
		t.Fatalf("source totals = %+v, want %+v", got, want)
	}
}

func TestDailySessionsSplitAtHouseholdMidnightAndKeepLaterSourcesSeparate(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	midnight := time.Date(2026, 11, 21, 0, 0, 0, 0, zone).UnixMilli()
	m := time.Minute.Milliseconds()
	a := Entry{ID: "a", CardID: "Card", PlayerID: "p", Source: "physical", SourceStartedAt: midnight - m,
		StartedAt: midnight - m, EndedAt: midnight + m}
	b := Entry{ID: "b", CardID: "Card", PlayerID: "p", Source: "kit_and_bard", SourceStartedAt: midnight + 2*m,
		StartedAt: midnight + 2*m, EndedAt: midnight + 3*m}
	entries := []Entry{b, a}
	filter := Filter{From: midnight - m, To: midnight + 4*m}
	rows := DailySessions(entries, filter, zone)
	if len(rows) != 3 || rows[0].Session.Source != "kit_and_bard" || rows[1].Day != "2026-11-21" ||
		rows[1].Session.StartedAt != midnight || rows[2].Day != "2026-11-20" || rows[2].Session.EndedAt != midnight {
		t.Fatalf("incorrect daily sessions: %#v", rows)
	}
	filter.From = midnight
	totals := SourceTotals(entries, filter)
	if len(totals) != 2 || totals[0].Sessions != 0 || totals[0].Milliseconds != m || totals[1].Sessions != 1 {
		t.Fatalf("source totals at boundary: %#v", totals)
	}
}

// Regression case: one chapter split every minute or so, with a 5-second
// gap and an empty row between the pieces.
func TestDailySessionsJoinSplitRowsOfOneChapter(t *testing.T) {
	s := time.Second.Milliseconds()
	start := time.Date(2026, 11, 22, 17, 20, 0, 0, time.UTC).UnixMilli()
	row := func(id, chapter string, from, to int64) Entry {
		return Entry{ID: id, PlayerID: "p", CardID: "Card", ChapterKey: chapter, TrackKey: "01", StartedAt: start + from*s, EndedAt: start + to*s}
	}
	blank := Entry{ID: "0", PlayerID: "p", CardID: "Card", StartedAt: start, EndedAt: start}
	paused := row("e", "003", 300, 330)
	paused.PausedAt = start + 330*s
	resumed := row("f", "003", 335, 360)
	resumed.ResumedAt = start + 335*s
	entries := []Entry{blank, row("a", "001", 4, 170), row("b", "002", 176, 211), row("c", "002", 216, 216), row("d", "002", 221, 277), paused, resumed}
	rows := DailySessions(entries, Filter{From: start, To: start + 3600*s}, time.UTC)
	if len(rows) != 1 {
		t.Fatalf("sessions: %#v", rows)
	}
	got := rows[0].Session.Entries
	want := []struct {
		id       string
		from, to int64
	}{{"a", 4, 170}, {"b", 176, 277}, {"e", 300, 330}, {"f", 335, 360}}
	if len(got) != len(want) {
		t.Fatalf("joined rows: %#v", got)
	}
	for i, w := range want {
		if got[i].ID != w.id || got[i].StartedAt != start+w.from*s || got[i].EndedAt != start+w.to*s {
			t.Fatalf("row %d: %#v", i, got[i])
		}
	}
	if rows[0].Session.ID != "0" {
		t.Fatalf("session id changed: %s", rows[0].Session.ID)
	}
}

func TestSimpleActivityGap(t *testing.T) {
	const start = 1_800_000_000_000
	const cutoff = 90_000
	for _, tc := range []struct {
		name     string
		gap      int64
		pause    bool
		reinsert bool
		wantRows int
	}{
		{name: "adjacent physical starts", reinsert: true, wantRows: 1},
		{name: "reinsertion just below cutoff", gap: cutoff - 1, reinsert: true, wantRows: 1},
		{name: "reinsertion at cutoff", gap: cutoff, reinsert: true, wantRows: 2},
		{name: "short pause measured from pause event", gap: cutoff - 1, pause: true, wantRows: 1},
		{name: "long pause on same playback", gap: cutoff, pause: true, wantRows: 2},
		{name: "legacy start with unknown source", gap: 45_000, wantRows: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, second := activityGapEntries(start, tc.gap, tc.pause, tc.reinsert)
			rows := DailySessions([]Entry{second, first}, Filter{From: start, To: second.EndedAt + 1}, time.UTC)
			if len(rows) != tc.wantRows {
				t.Fatalf("got %d rows, want %d: %#v", len(rows), tc.wantRows, rows)
			}
			if tc.wantRows == 1 {
				got := rows[0].Session
				if got.ID != first.ID || got.StartedAt != first.StartedAt || got.EndedAt != second.EndedAt ||
					!slices.Equal(got.Entries, []Entry{first, second}) {
					t.Fatalf("summary or details lost playback evidence: %#v", got)
				}
			}
		})
	}
}

func activityGapEntries(start, gap int64, pause, reinsert bool) (Entry, Entry) {
	first := Entry{ID: "first", PlayerID: "p", CardID: "card", ChapterKey: "chapter", StartedAt: start, EndedAt: start + 20_000}
	if pause || reinsert {
		first.Source, first.SourceStartedAt = "physical", first.StartedAt
	}
	second := first
	second.ID, second.StartedAt = "second", first.EndedAt+gap
	if reinsert {
		second.SourceStartedAt, second.InsertionObservedAt = second.StartedAt, second.StartedAt
	}
	if pause {
		first.PausedAt = first.EndedAt + 5_000
		second.StartedAt = first.PausedAt + gap
		second.ResumedAt = second.StartedAt
	}
	second.EndedAt = second.StartedAt + 10_000
	return first, second
}

func TestSimpleActivityKeepsCardAndRemoteStartBoundariesPerPlayer(t *testing.T) {
	const start = 1_800_000_000_000
	entries := []Entry{
		{ID: "physical", PlayerID: "p", CardID: "A", Source: "physical", SourceStartedAt: start, StartedAt: start, EndedAt: start + 5_000},
		{ID: "other player", PlayerID: "q", CardID: "A", StartedAt: start + 6_000, EndedAt: start + 7_000},
		{ID: "reinserted", PlayerID: "p", CardID: "A", Source: "physical", SourceStartedAt: start + 8_000, StartedAt: start + 8_000, EndedAt: start + 10_000},
		{ID: "other card", PlayerID: "p", CardID: "B", StartedAt: start + 11_000, EndedAt: start + 12_000},
		{ID: "unknown origin", PlayerID: "p", CardID: "A", StartedAt: start + 13_000, EndedAt: start + 14_000},
		{ID: "identified", PlayerID: "p", CardID: "A", Source: "kit_and_bard", SourceStartedAt: start + 13_000, StartedAt: start + 15_000, EndedAt: start + 16_000},
		{ID: "next remote start", PlayerID: "p", CardID: "A", Source: "kit_and_bard", SourceStartedAt: start + 17_000, StartedAt: start + 17_000, EndedAt: start + 18_000},
		{ID: "back to physical", PlayerID: "p", CardID: "A", Source: "physical", SourceStartedAt: start + 19_000, StartedAt: start + 19_000, EndedAt: start + 20_000},
	}
	rows := DailySessions(entries, Filter{From: start, To: start + 60_000}, time.UTC)
	want := []string{"back to physical", "next remote start", "unknown origin", "other card", "other player", "physical"}
	if len(rows) != len(want) {
		t.Fatalf("wrong row count: %#v", rows)
	}
	for i, row := range rows {
		if row.Session.ID != want[i] {
			t.Fatalf("row %d starts with %q, want %q", i, row.Session.ID, want[i])
		}
	}
}

func TestSimpleActivityClipsAGapAtHouseholdMidnight(t *testing.T) {
	zone := time.FixedZone("household", 3600)
	midnight := time.Date(2026, 11, 22, 0, 0, 0, 0, zone).UnixMilli()
	entries := []Entry{
		{ID: "before", PlayerID: "p", CardID: "A", ChapterKey: "1", StartedAt: midnight - 60_000, EndedAt: midnight - 20_000},
		{ID: "after", PlayerID: "p", CardID: "A", ChapterKey: "2", StartedAt: midnight + 20_000, EndedAt: midnight + 60_000},
	}
	rows := DailySessions(entries, Filter{From: midnight - 120_000, To: midnight + 120_000}, zone)
	if len(rows) != 2 || rows[0].Day != "2026-11-22" || rows[1].Day != "2026-11-21" ||
		rows[0].Session.ID != "before" || rows[1].Session.ID != "before" ||
		rows[0].Session.StartedAt != entries[1].StartedAt || rows[1].Session.EndedAt != entries[0].EndedAt {
		t.Fatalf("playback appeared in the midnight gap: %#v", rows)
	}
	rows = DailySessions(entries, Filter{From: midnight - 5000, To: midnight + 5000}, zone)
	if len(rows) != 0 {
		t.Fatalf("inactivity range produced a row: %#v", rows)
	}
}

func TestSimpleActivityKeepsAPlayingStreamOneRow(t *testing.T) {
	const start = 1_800_000_000_000
	ping := func(id string, at int64) Entry {
		return Entry{ID: id, PlayerID: "p", CardID: "card", ChapterKey: "02", TrackKey: "01", Source: "remote_unknown",
			SourceStartedAt: at, StartedAt: at, EndedAt: at, Stream: true}
	}
	keepAlive := (4*time.Minute + 55*time.Second).Milliseconds()
	for _, tc := range []struct {
		name     string
		edit     func(first, second *Entry)
		wantRows int
	}{
		{name: "keep-alive apart", wantRows: 1},
		{name: "not a stream", edit: func(f, s *Entry) { f.Stream, s.Stream = false, false }, wantRows: 2},
		{name: "paused stream", edit: func(f, _ *Entry) { f.PausedAt = f.EndedAt }, wantRows: 2},
		{name: "another track", edit: func(_, s *Entry) { s.TrackKey = "02" }, wantRows: 2},
		{name: "longer than the stream gap", edit: func(f, s *Entry) { s.StartedAt = f.EndedAt + StreamActivityGap.Milliseconds(); s.EndedAt = s.StartedAt }, wantRows: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, second := ping("first", start), ping("second", start+keepAlive)
			if tc.edit != nil {
				tc.edit(&first, &second)
			}
			rows := DailySessions([]Entry{first, second}, Filter{From: start, To: second.EndedAt + 1}, time.UTC)
			if len(rows) != tc.wantRows {
				t.Fatalf("got %d rows, want %d", len(rows), tc.wantRows)
			}
		})
	}
}
