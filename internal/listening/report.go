package listening

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"kitandbard/internal/history"
)

// source is everything a report is worked out from. days and finishes cover all that is
// kept for the scope; rows cover the period and are nil when History no longer holds it.
type source struct {
	days        []DayCard
	finishes    []Finish
	rows        []history.Entry
	chapters    map[string][]Chapter
	names       []ListeningPlayer
	zone        *time.Location
	today       string
	earliest    string // the first day the source can know about
	noFirstPlay bool
	rowsCovered bool
}

func buildReport(q Query, s source) ListeningReport {
	last := min(q.Last, s.today)
	r := ListeningReport{Timezone: s.zone.String(), Today: s.today, First: q.First, Last: q.Last, Running: q.First <= s.today && s.today <= q.Last,
		TrackedFrom: s.earliest, RowsCovered: s.rowsCovered, DaysCounted: DaysBetween(q.First, last),
		FirstPlays: !s.noFirstPlay && s.earliest != "" && s.earliest < q.First}
	inside := between(s.days, q.First, q.Last)
	all := dayTotals(s.days)
	r.addTotals(inside)
	r.addDays(all, last)
	r.DaysInARow, r.RowRunning = daysInARow(all, q, s.today)
	r.TopWeek, r.TopMonth = topWeek(all, q.First, last), topMonth(all, q.First, last)
	r.Previous = previousSpan(q, s, last)
	r.Played = playedCards(q, s, inside)
	for _, card := range r.Played {
		if card.Milliseconds >= MinListen.Milliseconds() {
			r.Cards++
		}
		if card.Finishes > 0 {
			r.Finished++
		}
	}
	r.Players = playerShares(inside, s.names)
	r.Repeats = repeats(s.rows)
	r.Calendar = calendar(all, s.today)
	return r
}

func between(days []DayCard, first, last string) []DayCard {
	var inside []DayCard
	for _, d := range days {
		if d.Day >= first && d.Day <= last {
			inside = append(inside, d)
		}
	}
	return inside
}

func (r *ListeningReport) addTotals(inside []DayCard) {
	r.Hours = make([]int64, 24)
	for _, d := range inside {
		r.Milliseconds += d.Milliseconds
		r.Chapters += d.Chapters
		r.Sessions += d.Sessions
		for hour, ms := range d.Hours {
			r.Hours[hour] += ms
		}
	}
	if r.DaysCounted > 0 {
		r.AverageMs = r.Milliseconds / int64(r.DaysCounted)
	}
}

func (r *ListeningReport) addDays(all map[string]ListeningDay, last string) {
	r.Days = []ListeningDay{}
	for day := r.First; day <= last; day = AddDays(day, 1) {
		total := all[day]
		total.Day = day
		r.Days = append(r.Days, total)
		if total.Milliseconds == 0 {
			continue
		}
		r.DaysListened++
		if r.TopDay == nil || total.Milliseconds > r.TopDay.Milliseconds {
			r.TopDay = &total
		}
	}
}

func dayTotals(days []DayCard) map[string]ListeningDay {
	cards := map[string]map[string]int64{}
	for _, d := range days {
		if cards[d.Day] == nil {
			cards[d.Day] = map[string]int64{}
		}
		cards[d.Day][d.CardID] += d.Milliseconds
	}
	totals := make(map[string]ListeningDay, len(cards))
	for day, played := range cards {
		total := ListeningDay{Day: day, CardID: mostPlayed(played)}
		for _, ms := range played {
			total.Milliseconds += ms
			if ms >= MinListen.Milliseconds() {
				total.Cards++
			}
		}
		totals[day] = total
	}
	return totals
}

// mostPlayed is the known card with the most time; a tie goes to the first card ID.
func mostPlayed(cards map[string]int64) string {
	best, card := int64(0), ""
	for _, id := range slices.Sorted(maps.Keys(cards)) {
		if id != "" && cards[id] > best {
			best, card = cards[id], id
		}
	}
	return card
}

// daysInARow is the run up to today for a period that reaches today (yesterday counts while
// today is empty), else the longest run inside the period.
func daysInARow(all map[string]ListeningDay, q Query, today string) (int, bool) {
	if q.First <= today && today <= q.Last {
		day := today
		if all[day].Milliseconds == 0 {
			day = AddDays(day, -1)
		}
		run := 0
		for ; all[day].Milliseconds > 0; day = AddDays(day, -1) {
			run++
		}
		return run, run > 0
	}
	best, run := 0, 0
	for day := q.First; day <= q.Last; day = AddDays(day, 1) {
		run++
		if all[day].Milliseconds == 0 {
			run = 0
		}
		best = max(best, run)
	}
	return best, false
}

func spanTotal(all map[string]ListeningDay, first, last string) int64 {
	var ms int64
	for day := first; day <= last; day = AddDays(day, 1) {
		ms += all[day].Milliseconds
	}
	return ms
}

// topWeek considers Monday to Sunday weeks wholly inside the period.
func topWeek(all map[string]ListeningDay, first, last string) *ListeningSpan {
	start := monday(first)
	if start < first {
		start = AddDays(start, 7)
	}
	var best *ListeningSpan
	for ; AddDays(start, 6) <= last; start = AddDays(start, 7) {
		ms := spanTotal(all, start, AddDays(start, 6))
		if ms > 0 && (best == nil || ms > best.Milliseconds) {
			best = &ListeningSpan{First: start, Last: AddDays(start, 6), Milliseconds: ms}
		}
	}
	return best
}

// topMonth considers months that start inside the period; the running one counts so far.
func topMonth(all map[string]ListeningDay, first, last string) *ListeningSpan {
	start := first
	if first[8:] != "01" {
		start = addMonths(first[:8]+"01", 1)
	}
	var best *ListeningSpan
	for ; start <= last; start = addMonths(start, 1) {
		end := min(AddDays(addMonths(start, 1), -1), last)
		ms := spanTotal(all, start, end)
		if ms > 0 && (best == nil || ms > best.Milliseconds) {
			best = &ListeningSpan{First: start, Last: end, Milliseconds: ms}
		}
	}
	return best
}

func monday(day string) string {
	civil, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return AddDays(day, -((int(civil.Weekday()) + 6) % 7))
}

func addMonths(first string, months int) string {
	civil, err := time.Parse(time.DateOnly, first)
	if err != nil {
		return first
	}
	return civil.AddDate(0, months, 0).Format(time.DateOnly)
}

// previousSpan is the period before this one, as far into it as this one has run. It is nil
// when that time is not wholly known.
func previousSpan(q Query, s source, last string) *ListeningSpan {
	counted := DaysBetween(q.First, last)
	first := AddDays(q.First, -DaysBetween(q.First, q.Last))
	switch q.Kind {
	case KindMonth:
		first = addMonths(q.First, -1)
	case KindYear:
		first = addMonths(q.First, -12)
	}
	if counted == 0 || s.earliest == "" || s.earliest > first {
		return nil
	}
	end := AddDays(q.First, -1)
	if last < q.Last {
		end = min(end, AddDays(first, counted-1))
	}
	span := &ListeningSpan{First: first, Last: end, Finished: len(finishedCards(s, first, end))}
	cards := map[string]int64{}
	for _, d := range between(s.days, first, end) {
		span.Milliseconds += d.Milliseconds
		span.Sessions += d.Sessions
		cards[d.CardID] += d.Milliseconds
	}
	for _, ms := range cards {
		if ms >= MinListen.Milliseconds() {
			span.Cards++
		}
	}
	return span
}

func finishedCards(s source, first, last string) map[string]int {
	found := map[string]int{}
	for _, f := range s.finishes {
		if day := dayOf(f.At, s.zone); day >= first && day <= last {
			found[f.CardID]++
		}
	}
	return found
}

// playedCards ranks the period's cards by time, then by days played. A tie after that goes
// by card ID, so the order never changes between two looks.
func playedCards(q Query, s source, inside []DayCard) []ListeningCard {
	type sum struct {
		ms   int64
		days map[string]bool
	}
	sums := map[string]*sum{}
	for _, d := range inside {
		if sums[d.CardID] == nil {
			sums[d.CardID] = &sum{days: map[string]bool{}}
		}
		sums[d.CardID].ms += d.Milliseconds
		sums[d.CardID].days[d.Day] = true
	}
	before, weeks := earlierPlays(s.days, q)
	finished := finishedCards(s, q.First, q.Last)
	rows := map[string][]history.Entry{}
	for _, row := range s.rows {
		rows[row.CardID] = append(rows[row.CardID], row)
	}
	cards := make([]ListeningCard, 0, len(sums))
	for id, total := range sums {
		card := ListeningCard{CardID: id, Milliseconds: total.ms, Days: len(total.days), Finishes: finished[id], FirstPlay: !before[id]}
		for week := monday(min(q.Last, s.today)); weeks[id][week]; week = AddDays(week, -7) {
			card.WeeksRunning++
		}
		if list := s.chapters[id]; s.rowsCovered && card.Finishes == 0 {
			card.Reached, card.Chapters = Reached(list, rows[id]), len(list)
		}
		cards = append(cards, card)
	}
	slices.SortFunc(cards, func(a, b ListeningCard) int {
		return cmp.Or(cmp.Compare(b.Milliseconds, a.Milliseconds), cmp.Compare(b.Days, a.Days), cmp.Compare(a.CardID, b.CardID))
	})
	return cards
}

// earlierPlays is which cards were played before the period, and the weeks (by their Monday)
// each card was played in up to its end.
func earlierPlays(days []DayCard, q Query) (before map[string]bool, weeks map[string]map[string]bool) {
	before, weeks = map[string]bool{}, map[string]map[string]bool{}
	for _, d := range days {
		if d.Milliseconds < MinListen.Milliseconds() || d.Day > q.Last {
			continue
		}
		if d.Day < q.First {
			before[d.CardID] = true
		}
		if weeks[d.CardID] == nil {
			weeks[d.CardID] = map[string]bool{}
		}
		weeks[d.CardID][monday(d.Day)] = true
	}
	return before, weeks
}

func playerShares(inside []DayCard, names []ListeningPlayer) []ListeningPlayer {
	shares := []ListeningPlayer{}
	for _, player := range names {
		cards := map[string]int64{}
		for _, d := range inside {
			if d.PlayerID == player.PlayerID {
				player.Milliseconds += d.Milliseconds
				cards[d.CardID] += d.Milliseconds
			}
		}
		player.CardID = mostPlayed(cards)
		if player.Milliseconds > 0 {
			shares = append(shares, player)
		}
	}
	slices.SortStableFunc(shares, func(a, b ListeningPlayer) int { return cmp.Compare(b.Milliseconds, a.Milliseconds) })
	return shares
}

// repeats lists up to ten chapters played three times or more.
func repeats(rows []history.Entry) []ListeningChapter {
	type key struct{ card, chapter string }
	found := map[key]ListeningChapter{}
	for _, play := range chapterPlays(rows) {
		k := key{play.CardID, play.ChapterKey}
		chapter := found[k]
		chapter.CardID, chapter.Key = play.CardID, play.ChapterKey
		chapter.Plays++
		chapter.Title = cmp.Or(play.ChapterTitle, chapter.Title)
		found[k] = chapter
	}
	list := []ListeningChapter{}
	for _, chapter := range found {
		if chapter.Plays >= 3 && chapter.CardID != "" {
			list = append(list, chapter)
		}
	}
	slices.SortFunc(list, func(a, b ListeningChapter) int {
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.CardID, b.CardID), cmp.Compare(a.Key, b.Key))
	})
	return list[:min(10, len(list))]
}

// calendar is whole weeks from a year ago to today.
func calendar(all map[string]ListeningDay, today string) []ListeningDay {
	days := []ListeningDay{}
	for day := monday(AddDays(today, -364)); day <= today; day = AddDays(day, 1) {
		if total := all[day]; total.Milliseconds > 0 {
			days = append(days, total)
		}
	}
	return days
}
