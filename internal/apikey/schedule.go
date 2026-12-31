package apikey

import "time"

// Open reports whether the key takes commands at now: not paused, and inside one of
// its windows in the household timezone (always, when it has none).
func (j Key) Open(now time.Time, loc *time.Location) bool {
	if j.Paused {
		return false
	}
	if len(j.Schedule) == 0 {
		return true
	}
	if loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	minute := local.Hour()*60 + local.Minute()
	today := dayBit(local.Weekday())
	yesterday := dayBit(local.AddDate(0, 0, -1).Weekday())
	for _, w := range j.Schedule {
		if w.open(today, yesterday, minute) {
			return true
		}
	}
	return false
}

func (w Opening) open(today, yesterday, minute int) bool {
	if w.From < w.To {
		return w.Days&today != 0 && minute >= w.From && minute < w.To
	}
	// Past midnight: the evening part on a listed day, the morning part on the day after.
	return (w.Days&today != 0 && minute >= w.From) || (w.Days&yesterday != 0 && minute < w.To)
}

// dayBit numbers Monday as bit 0 and Sunday as bit 6.
func dayBit(day time.Weekday) int { return 1 << ((int(day) + 6) % 7) }
