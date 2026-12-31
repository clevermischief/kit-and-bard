package history

import (
	"errors"
	"sort"
	"time"
)

const ReportLimit = 100000

var ErrReportTooLarge = errors.New("history report too large")

type DayTotal struct {
	Date         string `json:"date"`
	Milliseconds int64  `json:"milliseconds"`
}

type CardTotal struct {
	CardID       string `json:"card_id"`
	CardTitle    string `json:"card_title"`
	Inspectable  bool   `json:"inspectable"`
	Milliseconds int64  `json:"milliseconds"`
}

type Summary struct {
	Milliseconds int64         `json:"milliseconds"`
	Days         []DayTotal    `json:"days"`
	Cards        []CardTotal   `json:"cards"`
	Sources      []SourceTotal `json:"sources"`
	PlaySends    []PlaySend    `json:"play_sends"`
}

// ObservedMilliseconds clips a play to the filter; a single report adds zero.
func ObservedMilliseconds(e Entry, f Filter) int64 {
	return max(0, min(e.EndedAt, f.To)-max(e.StartedAt, f.From))
}

// Summarize counts player-minutes: simultaneous players each contribute their observed time.
func Summarize(entries []Entry, f Filter, location *time.Location) Summary {
	s := Summary{Days: []DayTotal{}, Cards: []CardTotal{}, Sources: SourceTotals(entries, f), PlaySends: []PlaySend{}}
	dayIndexes := make(map[string]int)
	start := time.UnixMilli(f.From).In(location)
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	for localDayStart(day, location).UnixMilli() < f.To {
		key := day.Format(time.DateOnly)
		dayIndexes[key] = len(s.Days)
		s.Days = append(s.Days, DayTotal{Date: key})
		day = day.AddDate(0, 0, 1)
	}
	cards := make(map[string]CardTotal)
	for _, e := range entries {
		ms := ObservedMilliseconds(e, f)
		if ms == 0 {
			continue
		}
		s.Milliseconds += ms
		c := cards[e.CardID]
		c.CardID, c.CardTitle, c.Inspectable = e.CardID, e.CardTitle, e.Inspectable
		c.Milliseconds += ms
		cards[e.CardID] = c
		addDays(s.Days, dayIndexes, e, f, location)
	}
	for _, c := range cards {
		s.Cards = append(s.Cards, c)
	}
	sort.Slice(s.Cards, func(i, j int) bool {
		if s.Cards[i].Milliseconds != s.Cards[j].Milliseconds {
			return s.Cards[i].Milliseconds > s.Cards[j].Milliseconds
		}
		return s.Cards[i].CardID < s.Cards[j].CardID
	})
	if len(s.Cards) > 10 {
		s.Cards = s.Cards[:10]
	}
	return s
}

func addDays(days []DayTotal, indexes map[string]int, e Entry, f Filter, location *time.Location) {
	end := min(e.EndedAt, f.To)
	for at := max(e.StartedAt, f.From); at < end; {
		local := time.UnixMilli(at).In(location)
		nextDate := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, time.UTC)
		next := min(end, localDayStart(nextDate, location).UnixMilli())
		if i, ok := indexes[local.Format(time.DateOnly)]; ok {
			days[i].Milliseconds += next - at
		}
		at = next
	}
}

// Some zones advance at midnight. Go can normalize that nonexistent midnight
// into the previous date; move forward to the first existing hour instead.
// Iterate civil dates in UTC so a normalized midnight cannot repeat a date.
func localDayStart(civil time.Time, location *time.Location) time.Time {
	at := time.Date(civil.Year(), civil.Month(), civil.Day(), 0, 0, 0, 0, location)
	key := civil.Format(time.DateOnly)
	for at.Format(time.DateOnly) < key {
		at = at.Add(time.Hour)
	}
	return at
}
