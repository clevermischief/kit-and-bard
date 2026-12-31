package listening

import (
	"testing"
	"time"
)

func total(day, card string, minutes int64) DayCard {
	return DayCard{Day: day, PlayerID: "p", CardID: card, Milliseconds: minutes * minute, Sessions: 1}
}

func TestReportDaysInARow(t *testing.T) {
	t.Parallel()
	days := []DayCard{total("2026-11-20", "a", 1), total("2026-11-21", "a", 1), total("2026-11-22", "a", 1), total("2026-12-04", "a", 1), total("2026-12-05", "a", 1)}
	for name, c := range map[string]struct {
		first, last, today string
		want               int
		running            bool
	}{
		"yesterday counts while today is empty": {"2026-11-30", "2026-12-06", "2026-12-06", 2, true},
		"two empty days end it":                 {"2026-12-01", "2026-12-31", "2026-12-07", 0, false},
		"a past period takes its longest":       {"2026-11-01", "2026-11-30", "2026-12-07", 3, false},
		"a run is cut at the period":            {"2026-11-21", "2026-11-30", "2026-12-07", 2, false},
	} {
		got := buildReport(Query{First: c.first, Last: c.last}, source{days: days, zone: time.UTC, today: c.today, earliest: "2026-11-20"})
		if got.DaysInARow != c.want || got.RowRunning != c.running {
			t.Errorf("%s: %d %v", name, got.DaysInARow, got.RowRunning)
		}
	}
}

func TestReportComparesTheSamePartOfThePeriodBefore(t *testing.T) {
	t.Parallel()
	days := []DayCard{total("2026-10-31", "a", 100), total("2026-11-02", "a", 5), total("2026-11-20", "a", 50), total("2026-12-01", "b", 7), total("2026-12-02", "a", 7)}
	src := source{days: days, zone: time.UTC, today: "2026-12-03", earliest: "2026-10-31"}
	got := buildReport(Query{First: "2026-12-01", Last: "2026-12-31", Kind: KindMonth}, src)
	if got.Previous == nil || got.Previous.First != "2026-11-01" || got.Previous.Last != "2026-11-03" || got.Previous.Milliseconds != 5*minute {
		t.Fatalf("%+v", got.Previous)
	}
	if got.DaysCounted != 3 || got.AverageMs != 14*minute/3 || len(got.Days) != 3 {
		t.Fatalf("%+v", got)
	}
	// Same time: the card played first by ID; only b is new this month.
	if !got.FirstPlays || got.Played[0].CardID != "a" || got.Played[0].FirstPlay || !got.Played[1].FirstPlay {
		t.Fatalf("%+v", got.Played)
	}
}

func TestReportComparesOnlyAWhollyKnownPeriod(t *testing.T) {
	t.Parallel()
	days := []DayCard{total("2026-10-31", "a", 100), total("2026-11-02", "a", 5), total("2026-11-20", "a", 50), total("2026-12-01", "b", 7), total("2026-12-02", "a", 7)}
	src := source{days: days, zone: time.UTC, today: "2026-12-03", earliest: "2026-11-02"}
	if buildReport(Query{First: "2026-12-01", Last: "2026-12-31", Kind: KindMonth}, src).Previous != nil {
		t.Fatal("a month known only in part was compared")
	}
	src.today = "2027-01-05"
	src.earliest = "2026-10-31"
	if whole := buildReport(Query{First: "2026-12-01", Last: "2026-12-31", Kind: KindMonth}, src).Previous; whole == nil || whole.Last != "2026-11-30" || whole.Milliseconds != 55*minute {
		t.Fatalf("%+v", whole)
	}
}

func TestReportTopWeekAndMonth(t *testing.T) {
	t.Parallel()
	days := []DayCard{total("2026-01-01", "a", 90), total("2026-01-06", "a", 10), total("2026-03-31", "a", 80), total("2026-04-01", "a", 80)}
	got := buildReport(Query{First: "2026-01-01", Last: "2026-12-31", Kind: KindYear}, source{days: days, zone: time.UTC, today: "2026-12-03", earliest: "2026-01-01"})
	if got.TopWeek == nil || got.TopWeek.First != "2026-03-30" || got.TopWeek.Milliseconds != 160*minute || got.TopMonth.First != "2026-01-01" || got.TopDay.Day != "2026-01-01" {
		t.Fatalf("%+v %+v %+v", got.TopWeek, got.TopMonth, got.TopDay)
	}
	if len(got.Calendar) != 4 || got.FirstPlays {
		t.Fatalf("%+v", got.Calendar)
	}
}
