package notify

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
)

// LevelsKey is the settings row that remembers which battery levels have already been
// alerted for each player, so a restart does not send them again.
const LevelsKey = "notifications.battery_levels"

// MaxLevels bounds the household's list of battery alert levels.
const MaxLevels = 5

// rearm is how far above a level a player must read before that level can alert again.
const rearm = 5

// levelsSent maps a player ID to the levels already alerted and not yet rearmed.
type levelsSent map[string][]int

// crossings works out, from the live fleet, which alerts are due and what to remember.
// Only an online, non-charging player with a reported level can cross a level. Charging
// alone never rearms a level: a player unplugged at 9% must not alert
// for 25% and 10% again; only reading rearm points above a level does.
func crossings(players []PlayerBattery, levels []int, sent levelsSent) ([]PlayerBattery, []int, levelsSent) {
	next := levelsSent{}
	for id, values := range sent {
		next[id] = slices.Clone(values)
	}
	var due []PlayerBattery
	var dueLevels []int
	for _, player := range players {
		if !player.Online || player.Battery == nil {
			continue
		}
		kept, lowest := crossed(int(*player.Battery), charging(player.Charging), levels, next[player.ID])
		if lowest > 0 {
			due, dueLevels = append(due, player), append(dueLevels, lowest)
		}
		if len(kept) == 0 {
			delete(next, player.ID)
		} else {
			next[player.ID] = kept
		}
	}
	return due, dueLevels, next
}

// crossed rearms each sent level the battery now reads rearm points above, then, unless the
// player is charging, marks every level the battery is at or below. A player that drops past
// several levels at once gets one alert, for the lowest; lowest is 0 when nothing new was
// crossed.
func crossed(battery int, charging bool, levels, sent []int) (kept []int, lowest int) {
	kept = slices.DeleteFunc(sent, func(level int) bool { return battery >= level+rearm || !slices.Contains(levels, level) })
	for _, level := range levels {
		if charging || battery > level || slices.Contains(kept, level) {
			continue
		}
		kept = append(kept, level)
		if lowest == 0 || level < lowest {
			lowest = level
		}
	}
	slices.Sort(kept)
	return kept, lowest
}

// checkLevels sends the battery-level alerts that are due and saves what was alerted
// before sending, so a crash between the two loses an alert rather than repeating one.
func (s *Service) checkLevels(ctx context.Context, players []PlayerBattery, levels []int) []Message {
	s.mu.Lock()
	sent := s.levels
	s.mu.Unlock()
	due, dueLevels, next := crossings(players, levels, sent)
	if maps.EqualFunc(sent, next, slices.Equal) {
		return nil
	}
	raw, err := json.Marshal(next)
	if err == nil {
		err = s.opts.Repository.PutSetting(ctx, LevelsKey, raw)
	}
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "battery levels already alerted not saved; alerts held back")
		return nil
	}
	s.mu.Lock()
	s.levels = next
	s.mu.Unlock()
	var messages []Message
	for i, player := range due {
		priority := 3
		if dueLevels[i] <= 10 {
			priority = 4
		}
		messages = append(messages, Message{Event: EventBatteryLevel, Key: EventBatteryLevel + ":" + player.ID, Priority: priority,
			Title: s.text.Text("notify_level_title"),
			Body:  s.text.Text("notify_level_body", "name", player.Name, "level", strconv.FormatInt(*player.Battery, 10))})
	}
	return messages
}

func validLevels(levels []int) bool {
	if len(levels) > MaxLevels {
		return false
	}
	for i, level := range levels {
		if level < 1 || level > 99 || slices.Contains(levels[:i], level) {
			return false
		}
	}
	return true
}
