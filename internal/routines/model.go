// Package routines holds the pure routine core: definitions and their validation,
// start-time scheduling and the run state machine. It owns no clock, storage, network or
// goroutine; the runtime feeds it player observations, timers and command results.
package routines

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// Step kinds, as stored in a definition.
const (
	StepVolume  = "volume"
	StepRamp    = "ramp"
	StepLight   = "light"
	StepPlay    = "play"
	StepNext    = "next"
	StepWait    = "wait"
	StepSleep   = "sleep"
	StepPauses  = "pauses"
	StepRoutine = "routine"
	StepStop    = "stop"
)

// What a play step waits for when it waits for the end.
const (
	ScopeCard    = ""
	ScopeChapter = "chapter"
	ScopeTrack   = "track"
)

// Bounds for a definition.
const (
	MaxSteps   = 30
	MaxTimes   = 8
	MaxChain   = 5 // "Run routine" steps in a row, so two routines cannot call each other forever
	MaxNameLen = 60
	maxKeyLen  = 128
	allDays    = "1111111"
)

var ErrInvalid = errors.New("invalid routine")

// ValidationError names the field that failed with a code the web app translates.
type ValidationError struct {
	Step  int    // 1-based step number, 0 for a routine field
	Field string // e.g. "name", "times", "card"
}

func (e *ValidationError) Error() string { return "invalid routine field " + e.Field }
func (e *ValidationError) Unwrap() error { return ErrInvalid }

// Definition is a routine as the builder saves it. Times are "HH:MM" in the server
// timezone; Days is seven 0/1 digits, Monday first.
type Definition struct {
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	Days    string   `json:"days"`
	Times   []string `json:"times"`
	Players []string `json:"players"`
	Steps   []Step   `json:"steps"`
}

// Step is one action. Only the fields of its kind are kept by Validate.
type Step struct {
	Type       string `json:"type"`
	Level      int    `json:"level,omitempty"`  // volume, ramp: 0-16
	From       *int   `json:"from,omitempty"`   // ramp: start level 0-16; nil starts from the current volume
	Colour     string `json:"colour,omitempty"` // light: #rrggbb
	CardID     string `json:"card_id,omitempty"`
	ChapterKey string `json:"chapter_key,omitempty"`
	TrackKey   string `json:"track_key,omitempty"`
	Scope      string `json:"scope,omitempty"`         // play with keys: "chapter" (default) or "track"
	Wait       bool   `json:"wait,omitempty"`          // play, next: wait for it to end
	Seconds    int    `json:"seconds,omitempty"`       // wait, sleep, ramp length, pauses: time to press play
	Pauses     int    `json:"pauses,omitempty"`        // pauses: how many
	After      int    `json:"after_seconds,omitempty"` // pauses: start after
	RoutineID  int64  `json:"routine_id,omitempty"`
}

// Refs answers whether referenced things exist. Nil functions accept nothing.
type Refs struct {
	Card    func(id string) bool
	Player  func(id string) bool
	Routine func(id int64) bool
	Self    int64 // the routine being saved, 0 when new
}

// Validate returns a normalised copy of def or a *ValidationError.
func Validate(def Definition, refs Refs) (Definition, error) {
	out := Definition{Name: strings.TrimSpace(def.Name), Enabled: def.Enabled, Days: def.Days}
	if n := utf8.RuneCountInString(out.Name); n < 1 || n > MaxNameLen {
		return Definition{}, &ValidationError{Field: "name"}
	}
	if out.Days == "" {
		out.Days = allDays
	}
	if !validDays(out.Days) {
		return Definition{}, &ValidationError{Field: "days"}
	}
	times, ok := normaliseTimes(def.Times)
	if !ok {
		return Definition{}, &ValidationError{Field: "times"}
	}
	out.Times = times
	players, ok := uniqueKnown(def.Players, refs.Player)
	if !ok {
		return Definition{}, &ValidationError{Field: "players"}
	}
	out.Players = players
	if len(def.Steps) < 1 || len(def.Steps) > MaxSteps {
		return Definition{}, &ValidationError{Field: "steps"}
	}
	out.Steps = make([]Step, 0, len(def.Steps))
	for i, step := range def.Steps {
		clean, field := validateStep(step, refs)
		if field != "" {
			return Definition{}, &ValidationError{Step: i + 1, Field: field}
		}
		out.Steps = append(out.Steps, clean)
	}
	return out, nil
}

func validDays(days string) bool {
	if len(days) != 7 {
		return false
	}
	return strings.Trim(days, "01") == ""
}

// ParseClock reads "HH:MM" (24-hour) into minutes after midnight.
func ParseClock(value string) (int, bool) {
	if len(value) != 5 || value[2] != ':' {
		return 0, false
	}
	h, okH := twoDigits(value[0:2])
	m, okM := twoDigits(value[3:5])
	if !okH || !okM || h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func twoDigits(s string) (int, bool) {
	if s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, false
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), true
}

func normaliseTimes(times []string) ([]string, bool) {
	seen := make(map[int]bool, len(times))
	for _, t := range times {
		minute, ok := ParseClock(t)
		if !ok {
			return nil, false
		}
		seen[minute] = true
	}
	if len(seen) > MaxTimes {
		return nil, false
	}
	out := make([]string, 0, len(seen))
	for minute := range 24 * 60 {
		if seen[minute] {
			out = append(out, clock(minute))
		}
	}
	return out, true
}

func clock(minute int) string {
	h, m := minute/60, minute%60
	return string([]byte{byte('0' + h/10), byte('0' + h%10), ':', byte('0' + m/10), byte('0' + m%10)})
}

func uniqueKnown(ids []string, known func(string) bool) ([]string, bool) {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if known == nil || !known(id) {
			return nil, false
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, true
}

func within(v, lo, hi int) bool { return v >= lo && v <= hi }

// validateStep returns the cleaned step, or the name of the field that failed.
func validateStep(s Step, refs Refs) (Step, string) {
	clean := Step{Type: s.Type}
	switch s.Type {
	case StepVolume, StepRamp:
		return validateVolume(s)
	case StepLight:
		if !validColour(s.Colour) {
			return Step{}, "colour"
		}
		clean.Colour = strings.ToLower(s.Colour)
	case StepPlay, StepNext:
		return validatePlay(s, refs)
	case StepWait, StepSleep:
		return validateDuration(s)
	case StepPauses:
		return validatePauses(s)
	case StepRoutine:
		if s.RoutineID <= 0 || s.RoutineID == refs.Self || refs.Routine == nil || !refs.Routine(s.RoutineID) {
			return Step{}, "routine"
		}
		clean.RoutineID = s.RoutineID
	case StepStop:
	default:
		return Step{}, "type"
	}
	return clean, ""
}

func validateVolume(s Step) (Step, string) {
	if !within(s.Level, 0, 16) {
		return Step{}, "level"
	}
	if s.Type == StepVolume {
		return Step{Type: s.Type, Level: s.Level}, ""
	}
	if !within(s.Seconds, 60, 3600) {
		return Step{}, "seconds"
	}
	if s.From != nil && !within(*s.From, 0, 16) {
		return Step{}, "from"
	}
	clean := Step{Type: s.Type, Level: s.Level, Seconds: s.Seconds}
	if s.From != nil {
		from := *s.From
		clean.From = &from
	}
	return clean, ""
}

func validateDuration(s Step) (Step, string) {
	lo, hi := 6, 3*3600
	if s.Type == StepSleep {
		lo, hi = 60, 12*3600
	}
	if !within(s.Seconds, lo, hi) {
		return Step{}, "seconds"
	}
	return Step{Type: s.Type, Seconds: s.Seconds}, ""
}

func validColour(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	return strings.Trim(strings.ToLower(c[1:]), "0123456789abcdef") == ""
}

func validatePlay(s Step, refs Refs) (Step, string) {
	if s.CardID == "" || refs.Card == nil || !refs.Card(s.CardID) {
		return Step{}, "card"
	}
	clean := Step{Type: s.Type, CardID: s.CardID, Wait: s.Wait}
	if s.Type == StepNext {
		return clean, ""
	}
	// A chapter start always carries its track: the firmware stops without one.
	if (s.ChapterKey == "") != (s.TrackKey == "") {
		return Step{}, "track"
	}
	if len(s.ChapterKey) > maxKeyLen || len(s.TrackKey) > maxKeyLen {
		return Step{}, "track"
	}
	clean.ChapterKey, clean.TrackKey = s.ChapterKey, s.TrackKey
	switch {
	case s.ChapterKey == "" && s.Scope != "":
		return Step{}, "scope"
	case s.ChapterKey != "" && s.Scope == "":
		clean.Scope = ScopeChapter
	case s.ChapterKey != "" && s.Scope != ScopeChapter && s.Scope != ScopeTrack:
		return Step{}, "scope"
	default:
		clean.Scope = s.Scope
	}
	return clean, ""
}

func validatePauses(s Step) (Step, string) {
	switch {
	case !within(s.Pauses, 1, 20):
		return Step{}, "pauses"
	case !within(s.Seconds, 30, 3600):
		return Step{}, "seconds"
	case !within(s.After, 0, 3*3600):
		return Step{}, "after_seconds"
	}
	return Step{Type: StepPauses, Pauses: s.Pauses, Seconds: s.Seconds, After: s.After}, ""
}
