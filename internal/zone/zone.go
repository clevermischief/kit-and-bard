// Package zone holds the household timezone: the clock that routine schedules, battery
// reminders and quiet hours follow. Until the household chooses one, it is the server's
// own timezone (TZ in a container). Players keep their own clocks for alarms and
// day/night modes; this does not change them.
package zone

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
	_ "time/tzdata" // the zone database ships in the binary, so any IANA name loads
)

// SettingsKey is the settings row holding the chosen IANA name.
const SettingsKey = "household.timezone"

// ErrInvalid reports a name that is not an IANA timezone.
var ErrInvalid = errors.New("invalid timezone")

// Store keeps the settings row.
type Store interface {
	Setting(context.Context, string) (json.RawMessage, bool, error)
	PutSetting(context.Context, string, json.RawMessage) error
}

// Choice is what Settings shows: the chosen name ("" uses the server's) and the server's own.
// ServerSet is true when TZ names the server's timezone (as a compose file does); the setup
// guide then does not ask for one. Configuration loads that zone as its own *time.Location, so
// only time.Local itself counts as unset: its name matches TZ too, so names cannot tell them apart.
type Choice struct {
	Timezone  string `json:"timezone"`
	Server    string `json:"server"`
	ServerSet bool   `json:"server_set"`
}

// Zone is safe for concurrent use; Location is read on every schedule tick.
type Zone struct {
	store  Store
	server *time.Location
	mu     sync.RWMutex
	name   string
	loc    *time.Location
}

// New loads the saved choice. A saved name that no longer loads falls back to the server's.
func New(ctx context.Context, store Store, server *time.Location) (*Zone, error) {
	if store == nil || server == nil {
		return nil, errors.New("zone needs a store and the server timezone")
	}
	z := &Zone{store: store, server: server, loc: server}
	raw, found, err := store.Setting(ctx, SettingsKey)
	if err != nil {
		return nil, err
	}
	var name string
	if found && json.Unmarshal(raw, &name) == nil {
		if loc, err := load(name); err == nil {
			z.name, z.loc = name, loc
		}
	}
	return z, nil
}

// Location is the household's timezone now.
func (z *Zone) Location() *time.Location {
	z.mu.RLock()
	defer z.mu.RUnlock()
	return z.loc
}

// Choice reports the choice and the server's timezone.
func (z *Zone) Choice() Choice {
	z.mu.RLock()
	defer z.mu.RUnlock()
	return Choice{Timezone: z.name, Server: z.server.String(), ServerSet: z.server != time.Local}
}

// Set saves an IANA name, or "" to follow the server's timezone again.
func (z *Zone) Set(ctx context.Context, name string) (Choice, error) {
	loc := z.server
	if name != "" {
		var err error
		if loc, err = load(name); err != nil {
			return Choice{}, ErrInvalid
		}
	}
	raw, err := json.Marshal(name)
	if err != nil {
		return Choice{}, err
	}
	if err := z.store.PutSetting(ctx, SettingsKey, raw); err != nil {
		return Choice{}, err
	}
	z.mu.Lock()
	z.name, z.loc = name, loc
	z.mu.Unlock()
	return z.Choice(), nil
}

// load accepts only IANA names, never "Local" (the server's own clock, chosen with "").
func load(name string) (*time.Location, error) {
	if name == "" || name == "Local" || len(name) > 64 {
		return nil, ErrInvalid
	}
	loc, err := time.LoadLocation(name)
	if err != nil || loc.String() != name {
		return nil, ErrInvalid
	}
	return loc, nil
}
