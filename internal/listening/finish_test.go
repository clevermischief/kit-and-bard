package listening

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/history"
)

const minute = int64(60000)

func book(n int) []Chapter {
	list := make([]Chapter, n)
	for i := range list {
		list[i] = Chapter{Key: fmt.Sprintf("%02d", i+1), Seconds: 600}
	}
	return list
}

func heard(chapter int, start, length int64) history.Entry {
	return history.Entry{PlayerID: "p", CardID: "c", ChapterKey: fmt.Sprintf("%02d", chapter), StartedAt: start, EndedAt: start + length}
}

func run(from, to int, start int64) []history.Entry {
	var rows []history.Entry
	for c := from; c <= to; c++ {
		rows = append(rows, heard(c, start+int64(c-from)*10*minute, 10*minute))
	}
	return rows
}

func TestFinishRule(t *testing.T) {
	t.Parallel()
	day := 24 * 60 * minute
	skip := func(rows []history.Entry, i int) []history.Entry {
		return append(append([]history.Entry{}, rows[:i]...), rows[i+1:]...)
	}
	streamed := make([]Chapter, 26) // a streamed book: no lengths
	for i := range streamed {
		streamed[i] = Chapter{Key: fmt.Sprintf("%02d", i+1)}
	}
	short := book(12)
	short[5].Seconds = 10
	shortRows := run(1, 12, 1)
	shortRows[5].EndedAt = shortRows[5].StartedAt + 8000
	for name, test := range map[string]struct {
		chapters []Chapter
		rows     []history.Entry
		want     int
	}{
		"every chapter":                     {book(12), run(1, 12, 1), 1},
		"without the end chapter":           {book(12), run(1, 11, 1), 1},
		"without a middle chapter":          {book(12), skip(run(1, 12, 1), 5), 0},
		"95 percent of a long book":         {book(40), skip(run(1, 40, 1), 5), 1},
		"a book without both credits":       {book(26), run(2, 25, 1), 1},
		"two chapters by the first alone":   {book(2), run(1, 1, 1), 1},
		"one chapter":                       {book(1), run(1, 1, 1), 1},
		"one chapter resumed in a sitting":  {book(1), []history.Entry{heard(1, 1, minute), heard(1, 5*minute, 5*minute)}, 1},
		"one chapter in two sittings":       {book(1), []history.Entry{heard(1, 1, minute), heard(1, 90*minute, minute)}, 2},
		"the whole card twice":              {book(12), append(run(1, 12, 1), run(1, 12, day)...), 2},
		"leftovers start no new listen":     {book(12), append(run(1, 12, 1), run(12, 12, 150*minute)...), 1},
		"chapters more than 30 days apart":  {book(12), append(run(1, 6, 1), run(7, 12, 31*day)...), 0},
		"a chapter a night":                 {book(12), append(run(1, 6, 1), run(7, 12, 12*day)...), 1},
		"a streamed book without credits":   {streamed, run(2, 25, 1), 1},
		"a short chapter by four fifths":    {short, shortRows, 1},
		"29 seconds is not enough":          {book(1), []history.Entry{heard(1, 1, 29000)}, 0},
		"30 seconds in pieces":              {book(1), []history.Entry{heard(1, 1, 15000), heard(1, 60000, 15000)}, 1},
		"a card whose chapters are unknown": {nil, run(1, 1, 1), 0},
	} {
		t.Run(name, func(t *testing.T) {
			if got := Finishes(test.chapters, nil, test.rows); len(got) != test.want {
				t.Fatalf("%d finishes, want %d: %+v", len(got), test.want, got)
			}
		})
	}
}

func TestFinishIsDatedWhenItHappens(t *testing.T) {
	t.Parallel()
	got := Finishes(book(1), nil, []history.Entry{heard(1, 1000, 10*minute)})
	if len(got) != 1 || got[0].At != 31000 || got[0].RowStart != 1000 || got[0].Chapters != 1 {
		t.Fatalf("%+v", got)
	}
}

// Replaying from each saved finish gives the same finishes as one replay of everything,
// also while the last row is still growing.
func TestFinishesContinueFromTheSavedOne(t *testing.T) {
	t.Parallel()
	for _, size := range []int{1, 2, 3, 12} {
		rows := append(run(1, size, 1), run(1, size, 48*60*minute)...)
		rows = append(rows, heard(1, 80*60*minute, 5*minute), heard(1, 80*60*minute+6*minute, 5*minute))
		whole, saved := Finishes(book(size), nil, rows), stepByStep(size, rows)
		if len(saved) != len(whole) {
			t.Fatalf("%d chapters: step by step %d, at once %d", size, len(saved), len(whole))
		}
		for i := range whole {
			if saved[i].At != whole[i].At {
				t.Fatalf("finish %d moved from %d to %d", i, whole[i].At, saved[i].At)
			}
		}
	}
}

func stepByStep(size int, rows []history.Entry) []Finish {
	var saved []Finish
	for n := range rows {
		for _, length := range []int64{minute, 10 * minute} {
			partial := append([]history.Entry{}, rows[:n+1]...)
			partial[n].EndedAt = min(partial[n].EndedAt, partial[n].StartedAt+length)
			saved = append(saved, continued(size, saved, partial)...)
		}
	}
	return saved
}

func continued(size int, saved []Finish, rows []history.Entry) []Finish {
	if len(saved) == 0 {
		return Finishes(book(size), nil, rows)
	}
	last := &saved[len(saved)-1]
	return Finishes(book(size), last, slices.DeleteFunc(rows, func(e history.Entry) bool { return e.StartedAt < last.RowStart }))
}

func TestBuildDaysSplitsAtMidnightAndCountsOnce(t *testing.T) {
	t.Parallel()
	zone, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	// 23:50 to 00:20 on the night the clocks go back, then a resume at 00:21.
	start := time.Date(2026, 10, 24, 23, 50, 0, 0, zone).UnixMilli()
	rows := []history.Entry{heard(1, start, 30*minute), heard(1, start+31*minute, 10000), heard(2, start+60*minute, 10000)}
	from, _ := DayStart("2026-10-24", zone)
	to, _ := DayStart("2026-10-26", zone)
	if to-from != 49*60*minute {
		t.Fatal("the long day was not seen")
	}
	days := BuildDays(rows, from, to, zone)
	if len(days) != 2 || days[0].Milliseconds != 10*minute || days[1].Milliseconds != 20*minute+20000 {
		t.Fatalf("%+v", days)
	}
	if days[0].Chapters != 1 || days[1].Chapters != 0 || days[0].Hours[23] != 10*minute || days[1].Hours[0] != 20*minute+20000 {
		t.Fatalf("%+v", days)
	}
	if days[0].Sessions != 1 || days[1].Sessions != 1 {
		t.Fatalf("a gap over 20 minutes starts a session: %+v", days)
	}
}
