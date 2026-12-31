package history

import (
	"sort"
	"time"
)

const SessionGap = 20 * time.Minute

// ActivityGap is the inactivity cutoff for a row in Simple Activity.
const ActivityGap = 90 * time.Second

// StreamActivityGap replaces ActivityGap between two rows of the same stream track when the
// earlier one was not seen pausing. A playing stream is recorded as short rows about one
// MQTT keep-alive (4m55s) apart, not as one continuous play, and a lost connection (the
// home internet down) leaves a longer hole. It matches actor.StreamResumeWithin, the
// window in which the stream clock also keeps its start.
const StreamActivityGap = 15 * time.Minute

type Session struct {
	ID        string  `json:"id"`
	Source    string  `json:"source"`
	StartedAt int64   `json:"started_at"`
	EndedAt   int64   `json:"ended_at"`
	Entries   []Entry `json:"entries"`
}

type DailySession struct {
	Session Session `json:"session"`
	Day     string  `json:"day"`
}

type ActivityDays struct {
	Timezone string         `json:"timezone"`
	Sessions []DailySession `json:"sessions"`
}

type SourceTotal struct {
	Source       string `json:"source"`
	Sessions     int    `json:"sessions"`
	Milliseconds int64  `json:"milliseconds"`
}

// PlaybackController attributes an observed play for Activity, after source evidence
// has been used to group sessions. Unmatched remote starts and older rows with no
// source both use the household's player default.
func PlaybackController(source string) string {
	switch source {
	case "physical", "kit_and_bard":
		return source
	default:
		return "player_assumed"
	}
}

func Sessions(entries []Entry) []Session {
	return groupSessions(entries, sameSession)
}

func groupSessions(entries []Entry, same func(Session, Entry) bool) []Session {
	flat := append([]Entry(nil), entries...)
	sort.Slice(flat, func(i, j int) bool {
		if flat[i].StartedAt == flat[j].StartedAt {
			return flat[i].ID < flat[j].ID
		}
		return flat[i].StartedAt < flat[j].StartedAt
	})
	current := make(map[string]int)
	sessions := make([]Session, 0)
	for _, entry := range flat {
		index, found := current[entry.PlayerID]
		if !found || !same(sessions[index], entry) {
			current[entry.PlayerID] = len(sessions)
			sessions = append(sessions, Session{ID: entry.ID, Source: entry.Source, StartedAt: entry.StartedAt, EndedAt: entry.EndedAt, Entries: []Entry{entry}})
			continue
		}
		session := &sessions[index]
		session.EndedAt = max(session.EndedAt, entry.EndedAt)
		session.Entries = append(session.Entries, entry)
		if session.Source == "" || session.Source == "remote_unknown" && entry.Source != "" {
			session.Source = entry.Source
		}
	}
	return sessions
}

func sameSession(s Session, e Entry) bool {
	first := s.Entries[0]
	if first.CardID != e.CardID || e.StartedAt-s.EndedAt > SessionGap.Milliseconds() {
		return false
	}
	if e.SourceStartedAt == first.SourceStartedAt || e.Source == "" {
		return true
	}
	if s.Source != "" && e.Source != s.Source {
		return compatibleRemoteSources(s.Source, e.Source)
	}
	return first.SourceStartedAt == 0 || e.SourceStartedAt == 0 || e.Source == "remote_unknown"
}

func compatibleRemoteSources(a, b string) bool {
	return a == "remote_unknown" && b != "physical" || b == "remote_unknown" && a != "physical"
}

func sameActivitySession(s Session, e Entry) bool {
	if s.Entries[0].CardID != e.CardID {
		return false
	}
	last := s.Entries[len(s.Entries)-1]
	end := s.EndedAt
	if last.PausedAt <= e.StartedAt {
		end = max(end, last.PausedAt)
	}
	return e.StartedAt-end < activityGap(last, e).Milliseconds() && sameActivitySource(s, e)
}

func activityGap(last, e Entry) time.Duration {
	if last.Stream && e.Stream && last.PausedAt == 0 && sameItem(last, e) {
		return StreamActivityGap
	}
	return ActivityGap
}

func sameActivitySource(s Session, e Entry) bool {
	if s.Source == "" || e.Source == "" {
		return true
	}
	if s.Source != e.Source {
		return compatibleRemoteSources(s.Source, e.Source)
	}
	if e.Source == "physical" || e.Source == "remote_unknown" || e.SourceStartedAt == 0 {
		return true
	}
	for i := len(s.Entries) - 1; i >= 0; i-- {
		previous := s.Entries[i]
		if previous.Source == e.Source && previous.SourceStartedAt != 0 {
			return previous.SourceStartedAt == e.SourceStartedAt
		}
	}
	return true
}

func DailySessions(entries []Entry, filter Filter, location *time.Location) []DailySession {
	rows := make([]DailySession, 0)
	for _, session := range groupSessions(entries, sameActivitySession) {
		if filter.Search != "" && len(SearchEntries(joinSplitEntries(session.Entries), filter.Search)) == 0 {
			continue
		}
		for at := max(session.StartedAt, filter.From); at <= session.EndedAt && at < filter.To; {
			t := time.UnixMilli(at).In(location)
			day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			next := localDayStart(day.AddDate(0, 0, 1), location).UnixMilli()
			if row, ok := activityRow(session, at, min(filter.To, next)); ok {
				row.Entries = joinSplitEntries(row.Entries)
				rows = append(rows, DailySession{Session: row, Day: day.Format(time.DateOnly)})
			}
			at = next
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Session.StartedAt > rows[j].Session.StartedAt })
	return rows
}

// SplitJoinGap is the longest break between two rows of the same chapter or track that
// joinSplitEntries treats as one play.
const SplitJoinGap = 15 * time.Second

// joinSplitEntries is for display only; stored rows never change. Previously a status
// reply could end a play every 10-60 seconds, leaving one chapter as several rows a few
// seconds apart with empty rows between them. Rows of the same chapter or track that close
// together read as one. Keep observed pauses and distinct starts in the details. Drop an
// empty row with no chapter or track when the session has other rows.
func joinSplitEntries(entries []Entry) []Entry {
	joined := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		last := len(joined) - 1
		if last >= 0 && sameItem(joined[last], entry) && continuesItem(joined[last], entry) &&
			entry.StartedAt-joined[last].EndedAt <= SplitJoinGap.Milliseconds() && entry.StartedAt >= joined[last].StartedAt {
			joined[last] = joinEntry(joined[last], entry)
			continue
		}
		joined = append(joined, entry)
	}
	kept := joined[:0:0]
	for _, entry := range joined {
		if entry.StartedAt == entry.EndedAt && entry.ChapterKey == "" && entry.TrackKey == "" && len(joined) > 1 {
			continue
		}
		kept = append(kept, entry)
	}
	if len(kept) == 0 {
		return joined
	}
	return kept
}

func sameItem(a, b Entry) bool {
	return a.CardID == b.CardID && a.ChapterKey == b.ChapterKey && a.TrackKey == b.TrackKey
}

func continuesItem(a, b Entry) bool {
	return a.PausedAt == 0 && b.ResumedAt == 0 &&
		(b.InsertionObservedAt == 0 || b.InsertionObservedAt == a.InsertionObservedAt) &&
		(a.SourceStartedAt == 0 || b.SourceStartedAt == 0 || a.SourceStartedAt == b.SourceStartedAt)
}

func joinEntry(into, next Entry) Entry {
	into.EndedAt = max(into.EndedAt, next.EndedAt)
	into.PausedAt = next.PausedAt
	if into.ChapterTitle == "" {
		into.ChapterTitle = next.ChapterTitle
	}
	if into.TrackTitle == "" {
		into.TrackTitle = next.TrackTitle
	}
	if into.Source == "" {
		into.Source = next.Source
	}
	into.Book = joinBook(into.Book, next.Book)
	return into
}

func activityRow(session Session, start, end int64) (Session, bool) {
	row := Session{ID: session.ID, Source: session.Source, StartedAt: end, EndedAt: start}
	for _, entry := range session.Entries {
		from, to := max(start, entry.StartedAt), min(end, entry.EndedAt)
		if from > to || from == to && (entry.StartedAt != entry.EndedAt || from == end) {
			continue
		}
		row.Entries = append(row.Entries, entry)
		row.StartedAt = min(row.StartedAt, from)
		row.EndedAt = max(row.EndedAt, to)
	}
	return row, len(row.Entries) > 0
}

func SourceTotals(entries []Entry, filter Filter) []SourceTotal {
	totals := map[string]SourceTotal{}
	for _, session := range Sessions(entries) {
		controller := PlaybackController(session.Source)
		total := totals[controller]
		total.Source = controller
		if session.StartedAt >= filter.From && session.StartedAt < filter.To {
			total.Sessions++
		}
		for _, e := range session.Entries {
			total.Milliseconds += ObservedMilliseconds(e, filter)
		}
		if total.Sessions > 0 || total.Milliseconds > 0 {
			totals[controller] = total
		}
	}
	result := make([]SourceTotal, 0, len(totals))
	for _, label := range []string{"physical", "kit_and_bard", "player_assumed"} {
		if total, ok := totals[label]; ok {
			result = append(result, total)
		}
	}
	return result
}
