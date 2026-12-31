// Package listening turns observed History rows into daily totals, finished cards and the
// figures of Stats and In review. It reads one household's own history
// and never sends or pools it.
package listening

import (
	"cmp"
	"slices"
	"time"

	"kitandbard/internal/history"
)

// MinListen is the play that makes a chapter, or a card in a period, count.
const MinListen = 30 * time.Second

// DayCard is what one player played of one card on one household day. Hours holds the
// milliseconds by local hour.
type DayCard struct {
	Day          string
	PlayerID     string
	CardID       string
	Milliseconds int64
	Chapters     int64
	Sessions     int64
	Hours        [24]int64
}

type dayKey struct{ day, player, card string }

// dayRows gathers the totals under way by day, player and card.
type dayRows struct {
	rows     map[dayKey]*DayCard
	from, to int64
	zone     *time.Location
}

func (d dayRows) at(when int64, e history.Entry) *DayCard {
	key := dayKey{dayOf(when, d.zone), e.PlayerID, e.CardID}
	if d.rows[key] == nil {
		d.rows[key] = &DayCard{Day: key.day, PlayerID: key.player, CardID: key.card}
	}
	return d.rows[key]
}

func (d dayRows) inside(when int64) bool { return when >= d.from && when < d.to }

func (d dayRows) addTime(e history.Entry) {
	for start, end := max(e.StartedAt, d.from), min(e.EndedAt, d.to); start < end; {
		next := min(end, nextHour(start, d.zone))
		row := d.at(start, e)
		row.Milliseconds += next - start
		row.Hours[time.UnixMilli(start).In(d.zone).Hour()] += next - start
		start = next
	}
}

// BuildDays totals the plays that fall in [from, to). Entries must also cover
// history.SessionGap before from, so that a session is counted once, on the day it starts.
func BuildDays(entries []history.Entry, from, to int64, zone *time.Location) []DayCard {
	d := dayRows{rows: map[dayKey]*DayCard{}, from: from, to: to, zone: zone}
	for _, e := range entries {
		d.addTime(e)
	}
	for _, play := range chapterPlays(entries) {
		if d.inside(play.StartedAt) {
			d.at(play.StartedAt, play).Chapters++
		}
	}
	for _, session := range history.Sessions(entries) {
		if d.inside(session.StartedAt) && observed(session) > 0 {
			d.at(session.StartedAt, session.Entries[0]).Sessions++
		}
	}
	result := make([]DayCard, 0, len(d.rows))
	for _, row := range d.rows {
		result = append(result, *row)
	}
	slices.SortFunc(result, func(a, b DayCard) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.PlayerID, b.PlayerID), cmp.Compare(a.CardID, b.CardID))
	})
	return result
}

func observed(s history.Session) int64 {
	var total int64
	for _, e := range s.Entries {
		total += e.EndedAt - e.StartedAt
	}
	return total
}

// chapterPlays joins pieces of one chapter's play less than history.ActivityGap apart and
// returns those with MinListen or more. EndedAt-StartedAt of a result is not its play time.
func chapterPlays(entries []history.Entry) []history.Entry {
	sorted := slices.Clone(entries)
	slices.SortStableFunc(sorted, func(a, b history.Entry) int { return cmp.Compare(a.StartedAt, b.StartedAt) })
	type open struct {
		play history.Entry
		ms   int64
	}
	var plays []history.Entry
	current := map[string]*open{}
	finish := func(o *open) {
		if o != nil && o.ms >= MinListen.Milliseconds() {
			plays = append(plays, o.play)
		}
	}
	for _, e := range sorted {
		if e.ChapterKey == "" || e.EndedAt == e.StartedAt {
			continue
		}
		o := current[e.PlayerID]
		if o == nil || o.play.CardID != e.CardID || o.play.ChapterKey != e.ChapterKey ||
			e.StartedAt-o.play.EndedAt >= history.ActivityGap.Milliseconds() {
			finish(o)
			o = &open{play: e}
			current[e.PlayerID] = o
		}
		o.ms += e.EndedAt - e.StartedAt
		o.play.EndedAt = max(o.play.EndedAt, e.EndedAt)
	}
	for _, o := range current {
		finish(o)
	}
	return plays
}

func dayOf(at int64, zone *time.Location) string {
	return time.UnixMilli(at).In(zone).Format(time.DateOnly)
}

// nextHour is the next instant the local hour changes. Every timezone offset and every
// clock change is a whole number of quarter hours.
func nextHour(at int64, zone *time.Location) int64 {
	const quarter = int64(15 * time.Minute / time.Millisecond)
	hour := time.UnixMilli(at).In(zone).Format("2006-01-02 15 -07:00")
	for next := (at/quarter + 1) * quarter; ; next += quarter {
		if time.UnixMilli(next).In(zone).Format("2006-01-02 15 -07:00") != hour {
			return next
		}
	}
}

// DayStart is the first instant of a household day. Some zones skip midnight when the
// clocks change; the day then starts at the first instant that carries its date.
func DayStart(day string, zone *time.Location) (int64, error) {
	civil, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return 0, err
	}
	at := time.Date(civil.Year(), civil.Month(), civil.Day(), 0, 0, 0, 0, zone)
	for at.Format(time.DateOnly) < day {
		at = at.Add(15 * time.Minute)
	}
	return at.UnixMilli(), nil
}

// AddDays moves a civil date; it never depends on a timezone.
func AddDays(day string, days int) string {
	civil, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return civil.AddDate(0, 0, days).Format(time.DateOnly)
}

// DaysBetween counts the civil days from first to last, both included.
func DaysBetween(first, last string) int {
	a, errA := time.Parse(time.DateOnly, first)
	b, errB := time.Parse(time.DateOnly, last)
	if errA != nil || errB != nil || b.Before(a) {
		return 0
	}
	return int(b.Sub(a).Hours()/24) + 1
}
