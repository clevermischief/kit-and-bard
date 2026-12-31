package history

import (
	"testing"
	"time"
)

func TestSummaryClipsSplitsLocalDaysAndExcludesGaps(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	instant := func(raw string) int64 {
		at, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			t.Fatal(err)
		}
		return at.UnixMilli()
	}
	f := Filter{From: instant("2026-10-24T22:00:00Z"), To: instant("2026-10-26T23:00:00Z")}
	entries := []Entry{
		{CardID: "a", StartedAt: f.From - 60000, EndedAt: f.To + 60000, Inspectable: true},
		{CardID: "b", StartedAt: f.From, EndedAt: f.From + 60000},
		{CardID: "single", StartedAt: f.From, EndedAt: f.From},
	}
	s := Summarize(entries, f, loc)
	if s.Milliseconds != 49*time.Hour.Milliseconds()+60000 || len(s.Days) != 2 || len(s.Cards) != 2 {
		t.Fatal(s)
	}
	if s.Days[0].Date != "2026-10-25" || s.Days[0].Milliseconds != 25*time.Hour.Milliseconds()+60000 || s.Days[1].Milliseconds != 24*time.Hour.Milliseconds() {
		t.Fatal(s.Days)
	}
	if s.Cards[0].CardID != "a" || !s.Cards[0].Inspectable {
		t.Fatal(s.Cards)
	}
}

func TestSummarySpringForwardZeroDaysAndDeterministicRanking(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 3, 29, 0, 0, 0, 0, loc)
	f := Filter{From: from.UnixMilli(), To: from.AddDate(0, 0, 2).UnixMilli()}
	var entries []Entry
	for _, id := range []string{"z", "b", "a", "c", "d", "e", "f", "g", "h", "i", "j"} {
		entries = append(entries, Entry{CardID: id, StartedAt: f.From, EndedAt: from.AddDate(0, 0, 1).UnixMilli()})
	}
	s := Summarize(entries, f, loc)
	if len(s.Cards) != 10 || s.Cards[0].CardID != "a" || s.Cards[9].CardID != "j" || s.Days[0].Milliseconds != 11*23*time.Hour.Milliseconds() || s.Days[1].Milliseconds != 0 {
		t.Fatal(s)
	}
	if empty := Summarize(nil, f, loc); len(empty.Days) != 2 || empty.Cards == nil || empty.Milliseconds != 0 {
		t.Fatal(empty)
	}
}

func TestSummaryMidnightDSTDoesNotRepeatOrLoseDays(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 9, 5, 0, 0, 0, 0, loc)
	to := time.Date(2026, 9, 8, 0, 0, 0, 0, loc)
	f := Filter{From: from.UnixMilli(), To: to.UnixMilli()}
	s := Summarize([]Entry{{CardID: "a", StartedAt: f.From, EndedAt: f.To}}, f, loc)
	if len(s.Days) != 3 || s.Days[1].Date != "2026-09-06" || s.Days[1].Milliseconds != 23*time.Hour.Milliseconds() || s.Milliseconds != 71*time.Hour.Milliseconds() {
		t.Fatal(s)
	}
}
