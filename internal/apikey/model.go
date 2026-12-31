// Package apikey keeps the household's API keys. A key is a scoped device key, not
// a user: chosen players and cards, a set of permissions, an optional schedule and
// expiry. The jukebox, a picture remote for a dashboard, tablet or kiosk, is one
// preset of a key. The secret is the credential; it is matched by its SHA-256 and kept
// sealed so Settings can show it again. What a key does goes in the command log
// under the key's name, never a child's.
package apikey

import (
	"errors"
	"kitandbard/internal/yoto"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Bounds.
const (
	MaxKeys       = 20
	MaxNameLength = 40
	MaxPlayers    = 16
	MaxCards      = 500
	MaxOrigins    = 8
	MaxWindows    = 14
	MaxPeople     = 16
)

// Which listener profiles a key's jukebox page shows: every profile (the default), a chosen
// list, or none. "linked" is how the first version stored the default; it reads as all.
const (
	PeopleAll    = "all"
	PeopleNone   = "none"
	PeopleChosen = "chosen"
	peopleLinked = "linked"
)

// Themes are the looks a jukebox page can open in; "system" follows the device.
func Themes() []string { return []string{"system", "light", "dark", "dim"} }

// Permissions a key can hold. The first seven are the player controls a jukebox had, with
// the same names, so a jukebox became a key without losing anything.
const (
	ControlPlay    = "play"    // play a card on a chosen player
	ControlChapter = "chapter" // choose a chapter when playing
	ControlRestart = "restart" // restart the current chapter
	ControlPause   = "pause"   // pause and resume
	ControlStop    = "stop"
	ControlSkip    = "skip" // previous and next
	ControlVolume  = "volume"

	PermPlayersRead  = "players.read"
	PermCardsRead    = "cards.read"
	PermPeopleRead   = "people.read"
	PermBatteryRead  = "battery.read"
	PermRoutinesRead = "routines.read"
	PermPauseAll     = "pause_all"
	PermSleepTimer   = "sleep_timer"
	PermNightLight   = "night_light"
	PermRoutinesRun  = "routines.run"
	PermPageJukebox  = "page.jukebox"
)

// AllControls is the player controls, in display order.
func AllControls() []string {
	return []string{ControlPlay, ControlChapter, ControlRestart, ControlPause, ControlStop, ControlSkip, ControlVolume}
}

// ReadPermissions are what a key may see.
func ReadPermissions() []string {
	return []string{PermPlayersRead, PermCardsRead, PermPeopleRead, PermBatteryRead, PermRoutinesRead}
}

// AllPermissions is every permission, in display order: see, play, player extras,
// routines, pages.
func AllPermissions() []string {
	out := append(ReadPermissions(), AllControls()...)
	return append(out, PermPauseAll, PermSleepTimer, PermNightLight, PermRoutinesRun, PermPageJukebox)
}

// Presets are the starting points a parent picks a key from; each sets the permissions.
const (
	PresetJukebox       = "jukebox"
	PresetSpeakerBridge = "speaker_bridge"
	PresetAutomation    = "automation"
	PresetReadOnly      = "read_only"
	PresetCustom        = "custom"
)

func Presets() []string {
	return []string{PresetJukebox, PresetSpeakerBridge, PresetAutomation, PresetReadOnly, PresetCustom}
}

// PresetPermissions is what a starting point switches on; Custom starts with nothing.
func PresetPermissions(preset string) []string {
	switch preset {
	case PresetJukebox:
		return append([]string{PermPlayersRead, PermCardsRead, PermPeopleRead, PermPageJukebox}, AllControls()...)
	case PresetSpeakerBridge:
		return []string{PermPlayersRead, PermCardsRead, ControlPlay, ControlPause, ControlStop, ControlVolume}
	case PresetAutomation:
		return append(append(ReadPermissions(), AllControls()...), PermPauseAll)
	case PresetReadOnly:
		return ReadPermissions()
	}
	return []string{}
}

var (
	ErrInvalid  = errors.New("invalid API key")
	ErrNotFound = errors.New("API key not found")
	ErrConflict = errors.New("API key changed")
	ErrTooMany  = errors.New("too many API keys")
	ErrCard     = errors.New("card not in the library")
	ErrExpired  = errors.New("key expired")
)

// Opening is one weekly opening: Days is a bit set from Monday (bit 0) to Sunday (bit 6);
// From and To are minutes after midnight in the household timezone. To before From runs
// past midnight into the next day.
type Opening struct {
	Days int `json:"days"`
	From int `json:"from"`
	To   int `json:"to"`
}

// Key is one link's scope. AllPlayers and AllCards follow players and cards added
// later; otherwise Players and Cards list them. An empty Schedule means always open.
type Key struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	AllPlayers bool     `json:"all_players"`
	Players    []string `json:"players"`
	AllCards   bool     `json:"all_cards"`
	Cards      []string `json:"cards"`
	// Preset is the starting point the key was made from (Presets); Permissions are what it
	// may do now (AllPermissions).
	Preset      string    `json:"preset"`
	Permissions []string  `json:"permissions"`
	Schedule    []Opening `json:"schedule"`
	Paused      bool      `json:"paused"`
	Origins     []string  `json:"origins"`
	// People is PeopleAll, PeopleChosen or PeopleNone; PeopleIDs lists the chosen ones.
	People    string  `json:"people"`
	PeopleIDs []int64 `json:"people_ids"`
	// Theme is the page's look until a screen picks its own.
	Theme string `json:"theme"`
	// ExpiresAt is when the key stops working, in Unix milliseconds; 0 is never.
	ExpiresAt  int64 `json:"expires_at"`
	CreatedAt  int64 `json:"created_at"`
	LastUsedAt int64 `json:"last_used_at"`
	// LastUsedIP is the client address of the key's latest use.
	LastUsedIP string `json:"last_used_ip"`
	Revision   int64  `json:"revision"`
	// SecretHash is the stored hash of the link secret. It never leaves the server; it
	// signs the key's cover addresses (ArtPass).
	SecretHash string `json:"-"`
	// SecretSealed is the link secret sealed with the master key; empty for a
	// jukebox made before secrets were kept.
	SecretSealed string `json:"-"`
	// Secret is the link secret, filled only for the parent's Settings answers so the
	// address can be opened or copied again. Empty when it was never kept.
	Secret string `json:"secret"`
}

// StoredSecret is what the store keeps of a key's secret: its hash, to find the key, and the
// secret sealed with the master key, to show the parent its address again.
type StoredSecret struct {
	Hash   string
	Sealed string
}

// Allows reports whether a permission is switched on.
func (j Key) Allows(permission string) bool { return slices.Contains(j.Permissions, permission) }

// Expired reports whether the key's expiry has passed.
func (j Key) Expired(nowMillis int64) bool { return j.ExpiresAt > 0 && nowMillis >= j.ExpiresAt }

// IsJukebox reports whether the key opens the jukebox page; the command log names it a jukebox.
func (j Key) IsJukebox() bool { return j.Allows(PermPageJukebox) }

// HasPlayer reports whether the key may use a player; all players means any known one.
func (j Key) HasPlayer(id string) bool { return j.AllPlayers || slices.Contains(j.Players, id) }

// HasCard reports whether the key's own list allows a card. A whole-library key
// still needs the card in the library, which the caller checks.
func (j Key) HasCard(id string) bool { return j.AllCards || slices.Contains(j.Cards, id) }

func validPermission(name string) bool { return slices.Contains(AllPermissions(), name) }

// clean normalises a key from a parent. It does not check that players and cards exist.
func (j Key) clean(retained ...string) (Key, error) {
	j.Name = strings.TrimSpace(j.Name)
	if j.Name == "" || utf8.RuneCountInString(j.Name) > MaxNameLength || strings.ContainsFunc(j.Name, unicode.IsControl) {
		return Key{}, ErrInvalid
	}
	var ok bool
	if j.Players, ok = cleanList(j.Players, MaxPlayers, func(id string) bool { return id != "" && len(id) <= 128 }, true); !ok {
		return Key{}, ErrInvalid
	}
	if j.Cards, ok = cleanList(j.Cards, MaxCards, func(id string) bool { return yoto.ValidCardID(id) || slices.Contains(retained, id) }, false); !ok {
		return Key{}, ErrInvalid
	}
	if j, ok = j.cleanAccess(); !ok {
		return Key{}, ErrInvalid
	}
	if j.AllPlayers {
		j.Players = []string{}
	}
	if j.AllCards {
		j.Cards = []string{}
	}
	if j.Schedule, ok = cleanSchedule(j.Schedule); !ok {
		return Key{}, ErrInvalid
	}
	if j.Origins, ok = cleanOrigins(j.Origins); !ok {
		return Key{}, ErrInvalid
	}
	if j, ok = j.cleanBrowsing(); !ok {
		return Key{}, ErrInvalid
	}
	return j, nil
}

// cleanAccess checks the permissions, preset and expiry. The jukebox page shows players and
// cards, so it needs both.
func (j Key) cleanAccess() (Key, bool) {
	var ok bool
	if j.Permissions, ok = cleanList(j.Permissions, len(AllPermissions()), validPermission, true); !ok {
		return j, false
	}
	if j.Preset == "" {
		j.Preset = PresetCustom
	}
	if !slices.Contains(Presets(), j.Preset) || j.ExpiresAt < 0 {
		return j, false
	}
	return j, !j.Allows(PermPageJukebox) || j.Allows(PermPlayersRead) && j.Allows(PermCardsRead)
}

// cleanBrowsing checks the people and theme; empty values take the defaults, so an older
// client that does not send them keeps working.
func (j Key) cleanBrowsing() (Key, bool) {
	if j.People == "" || j.People == peopleLinked {
		j.People = PeopleAll
	}
	if j.Theme == "" {
		j.Theme = "system"
	}
	if !slices.Contains([]string{PeopleAll, PeopleNone, PeopleChosen}, j.People) || !slices.Contains(Themes(), j.Theme) || len(j.PeopleIDs) > MaxPeople {
		return j, false
	}
	ids := []int64{}
	for _, id := range j.PeopleIDs {
		if id < 1 {
			return j, false
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	if j.People != PeopleChosen {
		ids = []int64{}
	}
	j.PeopleIDs = ids
	return j, true
}

// ShowsPerson reports whether the key shows a listener profile.
func (j Key) ShowsPerson(id int64) bool {
	switch j.People {
	case PeopleChosen:
		return slices.Contains(j.PeopleIDs, id)
	case PeopleNone:
		return false
	}
	return true
}

// cleanList deduplicates, keeping order unless sorted is asked for.
func cleanList(values []string, limit int, valid func(string) bool, sorted bool) ([]string, bool) {
	out := []string{}
	for _, value := range values {
		if !valid(value) {
			return nil, false
		}
		if !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	if sorted {
		slices.Sort(out)
	}
	return out, len(out) <= limit
}

func cleanSchedule(windows []Opening) ([]Opening, bool) {
	if len(windows) > MaxWindows {
		return nil, false
	}
	out := make([]Opening, 0, len(windows))
	for _, w := range windows {
		if w.Days < 1 || w.Days > 127 || w.From < 0 || w.From > 1439 || w.To < 0 || w.To > 1440 || w.From == w.To {
			return nil, false
		}
		out = append(out, w)
	}
	return out, true
}

// cleanOrigins accepts web origins only: scheme, host and optional port.
func cleanOrigins(origins []string) ([]string, bool) {
	return cleanList(origins, MaxOrigins, func(raw string) bool {
		u, err := url.Parse(raw)
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil &&
			u.Path == "" && u.RawQuery == "" && u.Fragment == "" && u.Scheme+"://"+u.Host == raw && raw == strings.ToLower(raw)
	}, true)
}
