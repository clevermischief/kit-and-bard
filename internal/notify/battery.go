package notify

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"kitandbard/internal/i18n"
)

// PlayerBattery is one published player's last known battery state.
type PlayerBattery struct {
	ID, Name string
	Online   bool
	Battery  *int64
	Charging *bool
}

// Reading is one battery log sample; nil fields were not reported.
type Reading struct {
	At       int64
	Battery  *int64
	Charging *bool
}

// BatteryHistory reads a player's battery log between two times in Unix milliseconds.
type BatteryHistory func(ctx context.Context, player string, from, to int64) ([]Reading, error)

// batteryWatch runs the charging nudge. At the evening time it lists players at or
// below the threshold that are not charging. The morning check reads the battery log from
// that evening, so it works after a restart or when the evening alert never went out; what
// it saw live since the evening is only the fallback when the log has nothing.
type batteryWatch struct {
	players                map[string]PlayerBattery
	low                    map[string]int64 // flagged in the evening, with the level then
	charged                map[string]bool  // seen charging since the evening
	eveningDay, morningDay string
}

// window is how long after the set time an alert may still go out, so a restart or a
// slow tick does not miss it; a restart inside the window can repeat it once.
const window = 15

// lookback is how far before the evening the morning check looks for a last reading, so a
// player switched off before the evening still has a level.
const lookback = 6 * time.Hour

func newBatteryWatch() batteryWatch {
	return batteryWatch{players: map[string]PlayerBattery{}, low: map[string]int64{}, charged: map[string]bool{}}
}

func (w *batteryWatch) observe(players []PlayerBattery) {
	clear(w.players)
	for _, player := range players {
		w.players[player.ID] = player
		if player.Charging != nil && *player.Charging {
			w.charged[player.ID] = true
		}
	}
}

// due returns the evening alert when it is due, and whether the morning check is due.
func (w *batteryWatch) due(now time.Time, cfg Battery, text *i18n.Catalog) ([]Message, bool) {
	minute, day := now.Hour()*60+now.Minute(), now.Format(time.DateOnly)
	var due []Message
	if inWindow(minute, cfg.Evening) && w.eveningDay != day {
		w.eveningDay = day
		if msg, ok := w.evening(cfg, text); ok && cfg.Enabled {
			due = append(due, msg)
		}
	}
	morning := inWindow(minute, cfg.Morning) && w.morningDay != day
	if morning {
		w.morningDay = day
	}
	return due, morning && cfg.Enabled
}

func inWindow(minute, target int) bool { return (minute-target+24*60)%(24*60) < window }

func (w *batteryWatch) evening(cfg Battery, text *i18n.Catalog) (Message, bool) {
	clear(w.low)
	clear(w.charged)
	var names []string
	for _, player := range sortedPlayers(w.players) {
		if player.Battery == nil || charging(player.Charging) || *player.Battery > int64(cfg.Threshold) {
			continue
		}
		w.low[player.ID] = *player.Battery
		names = append(names, text.Text("notify_player_level", "name", player.Name, "level", strconv.FormatInt(*player.Battery, 10)))
	}
	if len(names) == 0 {
		return Message{}, false
	}
	return Message{Event: EventBatteryEvening, Key: EventBatteryEvening, Title: text.Text("notify_evening_title"), Priority: 3,
		Body: text.Text("notify_evening_body", "players", strings.Join(names, text.Text("notify_list_separator")))}, true
}

// morningState is the watch's view at the morning check, copied so the log can be read
// without holding the service lock.
type morningState struct {
	players []PlayerBattery
	low     map[string]int64
	charged map[string]bool
}

func (w *batteryWatch) takeMorning() morningState {
	state := morningState{players: sortedPlayers(w.players), low: maps.Clone(w.low), charged: maps.Clone(w.charged)}
	clear(w.low)
	clear(w.charged)
	return state
}

// morning names each player that was not seen charging since the evening and whose last
// known level is at or below the threshold, with the time of a logged reading.
func (s *Service) morning(ctx context.Context, now time.Time, cfg Battery, state morningState) (Message, bool) {
	since := lastAt(now, cfg.Evening)
	var names []string
	for _, player := range state.players {
		if charging(player.Charging) || state.charged[player.ID] {
			continue
		}
		level, at, known, charged := s.lastReading(ctx, player, since, now)
		if charged {
			continue
		}
		if flagged, ok := state.low[player.ID]; !known && ok {
			level, known = flagged, true
		}
		if !known || level > int64(cfg.Threshold) {
			continue
		}
		names = append(names, s.levelText(player.Name, level, at))
	}
	if len(names) == 0 {
		return Message{}, false
	}
	text := s.text
	return Message{Event: EventBatteryMorning, Key: EventBatteryMorning, Title: text.Text("notify_morning_title"), Priority: 3,
		Body: text.Text("notify_morning_body", "players", strings.Join(names, text.Text("notify_list_separator")))}, true
}

// lastReading prefers an online player's live level; otherwise the newest logged level and
// its time. charged reports a logged charging sample since the evening.
func (s *Service) lastReading(ctx context.Context, player PlayerBattery, since, now time.Time) (level int64, at time.Time, known, charged bool) {
	if player.Online && player.Battery != nil {
		level, known = *player.Battery, true
	}
	if s.opts.History == nil {
		return level, at, known, false
	}
	readings, err := s.opts.History(ctx, player.ID, since.Add(-lookback).UnixMilli(), now.UnixMilli())
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "battery log unavailable for the morning check")
		return level, at, known, false
	}
	for _, reading := range readings {
		if reading.At >= since.UnixMilli() && charging(reading.Charging) {
			return level, at, known, true
		}
		if reading.Battery != nil && !known && reading.At >= at.UnixMilli() {
			level, at = *reading.Battery, time.UnixMilli(reading.At).In(now.Location())
		}
	}
	if !at.IsZero() {
		known = true
	}
	return level, at, known, false
}

func (s *Service) levelText(name string, level int64, at time.Time) string {
	value := strconv.FormatInt(level, 10)
	if at.IsZero() {
		return s.text.Text("notify_player_level", "name", name, "level", value)
	}
	return s.text.Text("notify_player_level_at", "name", name, "level", value, "time", at.Format("15:04"))
}

// lastAt is the latest time at or before now with the given minutes after midnight.
func lastAt(now time.Time, minutes int) time.Time {
	at := time.Date(now.Year(), now.Month(), now.Day(), minutes/60, minutes%60, 0, 0, now.Location())
	if at.After(now) {
		at = at.AddDate(0, 0, -1)
	}
	return at
}

func charging(value *bool) bool { return value != nil && *value }

func sortedPlayers(players map[string]PlayerBattery) []PlayerBattery {
	sorted := make([]PlayerBattery, 0, len(players))
	for _, player := range players {
		sorted = append(sorted, player)
	}
	slices.SortFunc(sorted, func(a, b PlayerBattery) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return sorted
}
