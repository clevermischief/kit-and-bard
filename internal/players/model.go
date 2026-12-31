// Package players owns household player preferences and historical snapshots.
package players

import (
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"kitandbard/internal/actor"
)

// Record stores historical readings, never proof of current connectivity.
type Record struct {
	ID, Name, Model, Alias string
	ShellColour            string
	SortOrder              int64
	Hidden, Active         bool
	HistoryPaused          bool
	HistoryRevision        int64
	LastCardID             string
	LastCardVersion        string
	Battery, Volume        *int64
	Charging               *bool
	ObservedAt             int64
}

// Collection includes inactive players so returning hardware keeps preferences.
type Collection struct {
	Revision int64
	Players  []Record
}

// Preference's position in Change.Players defines the household display order.
type Preference struct {
	ID, Alias     string
	Hidden        bool
	ShellColour   *string
	HistoryPaused *bool
}

type Change struct {
	Revision int64
	Players  []Preference
}

var (
	ErrInvalid  = errors.New("invalid player preferences")
	ErrConflict = errors.New("player preferences changed")
	ErrNotReady = errors.New("player discovery unavailable")
)

// ValidateChange is pure. Membership must match exactly and names stay local.
func ValidateChange(current Collection, change Change) (Change, error) {
	if current.Revision != change.Revision {
		return Change{}, ErrConflict
	}
	active := make(map[string]Record)
	for _, player := range current.Players {
		if player.Active {
			active[player.ID] = player
		}
	}
	if len(change.Players) != len(active) || len(change.Players) > 100 {
		return Change{}, ErrInvalid
	}
	result := Change{Revision: change.Revision, Players: make([]Preference, 0, len(active))}
	for _, pref := range change.Players {
		pref.Alias = strings.TrimSpace(pref.Alias)
		stored, exists := active[pref.ID]
		if !exists || !validAlias(pref.Alias) {
			return Change{}, ErrInvalid
		}
		colour := stored.ShellColour
		if pref.ShellColour != nil {
			colour = *pref.ShellColour
		}
		if !ValidShellColour(colour) {
			return Change{}, ErrInvalid
		}
		colour = ShellColour(colour)
		pref.ShellColour = &colour
		pref.HistoryPaused = historyPause(stored.HistoryPaused, pref.HistoryPaused)
		delete(active, pref.ID)
		result.Players = append(result.Players, pref)
	}
	return result, nil
}

func historyPause(current bool, requested *bool) *bool {
	if requested != nil {
		current = *requested
	}
	return &current
}

func validAlias(alias string) bool {
	if !utf8.ValidString(alias) || utf8.RuneCountInString(alias) > 80 {
		return false
	}
	return !strings.ContainsFunc(alias, unicode.IsControl)
}

func mergeRecord(previous Record, snapshot actor.Snapshot) Record {
	previous.ShellColour = ShellColour(previous.ShellColour)
	previous.ID, previous.Name, previous.Model = snapshot.Player.ID, snapshot.Player.Name, snapshot.Player.Model
	previous.Active = true
	if snapshot.LastCardID != "" {
		if previous.LastCardID != snapshot.LastCardID || snapshot.LastCardVersion != "" {
			previous.LastCardVersion = snapshot.LastCardVersion
		}
		previous.LastCardID = snapshot.LastCardID
	}
	if snapshot.Battery != nil {
		previous.Battery = copyValue(snapshot.Battery)
	}
	if snapshot.Volume != nil {
		previous.Volume = copyValue(snapshot.Volume)
	}
	if snapshot.Charging != nil {
		previous.Charging = copyValue(snapshot.Charging)
	}
	previous.ObservedAt = max(previous.ObservedAt, snapshot.ObservedAt)
	return previous
}

func display(snapshot actor.Snapshot, saved Record) actor.Snapshot {
	snapshot.ShellColour = ShellColour(saved.ShellColour)
	if saved.Alias != "" {
		snapshot.Player.Name = saved.Alias
	}
	if snapshot.LastCardID == "" {
		snapshot.LastCardID = saved.LastCardID
	}
	if snapshot.LastCardID == saved.LastCardID && snapshot.LastCardVersion == "" {
		snapshot.LastCardVersion = saved.LastCardVersion
	}
	if snapshot.Connection != "online" {
		snapshot.ControlRevision, snapshot.PlaybackControllable, snapshot.VolumeStep = "", false, nil
		snapshot.VolumeMax, snapshot.DayMode = nil, nil
		snapshot.LightControllable = false
		snapshot.SleepTimerActive, snapshot.SleepTimerSeconds, snapshot.SleepTimerObservedAt = nil, nil, 0
		snapshot.Playback, snapshot.CardPresence = "unknown", "unknown"
		snapshot.CardID, snapshot.TrackTitle, snapshot.ChapterTitle = "", "", ""
		snapshot.SlotCardID, snapshot.ChapterKey = "", ""
		snapshot.Position, snapshot.Duration = nil, nil
		snapshot.Battery, snapshot.Volume = copyValue(saved.Battery), copyValue(saved.Volume)
		snapshot.Charging = copyValue(saved.Charging)
		snapshot.ObservedAt = saved.ObservedAt
	}
	return cloneSnapshot(snapshot)
}

func cloneSnapshot(snapshot actor.Snapshot) actor.Snapshot {
	snapshot.Battery, snapshot.Volume = copyValue(snapshot.Battery), copyValue(snapshot.Volume)
	snapshot.Charging = copyValue(snapshot.Charging)
	snapshot.Position, snapshot.Duration = copyValue(snapshot.Position), copyValue(snapshot.Duration)
	snapshot.VolumeStep = copyValue(snapshot.VolumeStep)
	snapshot.VolumeMax, snapshot.DayMode = copyValue(snapshot.VolumeMax), copyValue(snapshot.DayMode)
	snapshot.SleepTimerActive, snapshot.SleepTimerSeconds = copyValue(snapshot.SleepTimerActive), copyValue(snapshot.SleepTimerSeconds)
	return snapshot
}

func copyValue[T any](value *T) *T {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

// Ordered returns a copy so sorting cannot mutate a caller's stored collection.
func Ordered(records []Record) []Record {
	result := append([]Record{}, records...)
	sort.Slice(result, func(i, j int) bool {
		if result[i].SortOrder == result[j].SortOrder {
			return result[i].ID < result[j].ID
		}
		return result[i].SortOrder < result[j].SortOrder
	})
	return result
}
