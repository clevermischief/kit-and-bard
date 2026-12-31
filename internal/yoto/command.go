package yoto

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Command is an MQTT command for one player, published to device/{id}/command/{Name}.
// Build commands with the constructors below; they enforce the firmware guardrails.
type Command struct {
	Name    string
	payload any
}

// Topic returns the MQTT topic for sending c to a player.
func (c Command) Topic(deviceID string) string {
	return "device/" + deviceID + "/command/" + c.Name
}

// Payload returns the JSON body. Commands without arguments send "{}".
func (c Command) Payload() ([]byte, error) {
	if c.payload == nil {
		return []byte("{}"), nil
	}
	b, err := json.Marshal(c.payload)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", c.Name, err)
	}
	return b, nil
}

// Errors returned by the command constructors.
var (
	ErrInvalidCardID     = errors.New("card ID must be 1-32 letters or digits")
	ErrInvalidKey        = errors.New("chapter and track keys must be at most 128 characters")
	ErrChapterNeedsTrack = errors.New("card/start with a chapter key also needs a track key")
	ErrNoNightLight      = errors.New("this player has no night light")
	ErrOutOfRange        = errors.New("value out of range")
)

var cardIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,32}$`)

const (
	maxKeyLen       = 128
	maxVolume       = 100
	maxSleepTimer   = 12 * time.Hour
	cardURIPrefix   = "https://yoto.io/"
	commandCardPlay = "card/start"
)

// CardStartRequest selects what to play. ChapterKey and TrackKey are optional, but a chapter
// without a track makes the firmware stop, so CardStart rejects it. Official card keys can be
// random IDs, not numbers.
type CardStartRequest struct {
	CardID     string
	ChapterKey string
	TrackKey   string
	SecondsIn  *int
}

type cardStartPayload struct {
	URI        string `json:"uri"`
	ChapterKey string `json:"chapterKey,omitempty"`
	TrackKey   string `json:"trackKey,omitempty"`
	SecondsIn  *int   `json:"secondsIn,omitempty"`
}

// CardStart plays a card, optionally from a chapter, track and position.
// There is no seek or next/previous command: those are all CardStart at a position.
func CardStart(req CardStartRequest) (Command, error) {
	if !ValidCardID(req.CardID) {
		return Command{}, ErrInvalidCardID
	}
	if len(req.ChapterKey) > maxKeyLen || len(req.TrackKey) > maxKeyLen {
		return Command{}, ErrInvalidKey
	}
	if req.ChapterKey != "" && req.TrackKey == "" {
		return Command{}, ErrChapterNeedsTrack
	}
	if req.SecondsIn != nil && *req.SecondsIn < 0 {
		return Command{}, fmt.Errorf("secondsIn %d: %w", *req.SecondsIn, ErrOutOfRange)
	}
	return Command{Name: commandCardPlay, payload: cardStartPayload{
		URI:        cardURIPrefix + req.CardID,
		ChapterKey: req.ChapterKey,
		TrackKey:   req.TrackKey,
		SecondsIn:  req.SecondsIn,
	}}, nil
}

// Pause, Resume and Stop control the current card.
func Pause() Command  { return Command{Name: "card/pause"} }
func Resume() Command { return Command{Name: "card/resume"} }
func Stop() Command   { return Command{Name: "card/stop"} }

// StatusRequest asks for a data/status message; status is only sent on request.
func StatusRequest() Command { return Command{Name: "status/request"} }

// EventsRequest asks for a fresh data/events message.
func EventsRequest() Command { return Command{Name: "events/request"} }

// SetVolume sets the volume in percent (0-100). Players report it back in steps of VolumeMax.
func SetVolume(percent int) (Command, error) {
	if percent < 0 || percent > maxVolume {
		return Command{}, fmt.Errorf("volume %d: %w", percent, ErrOutOfRange)
	}
	return Command{Name: "volume/set", payload: struct {
		Volume int `json:"volume"`
	}{percent}}, nil
}

// SetSleepTimer starts a sleep timer of d (whole seconds, up to 12 hours); 0 cancels it.
// When it ends the firmware fades out, stops, and restores the volume from when it started.
func SetSleepTimer(d time.Duration) (Command, error) {
	if d < 0 || d > maxSleepTimer {
		return Command{}, fmt.Errorf("sleep timer %s: %w", d, ErrOutOfRange)
	}
	return Command{Name: "sleep-timer/set", payload: struct {
		Seconds int `json:"seconds"`
	}{int(d / time.Second)}}, nil
}

// HasNightLight reports whether a player type has a night light. Minis do not, and answer
// FAIL to ambients/set. Unknown types are allowed, so newer hardware is not locked out.
func HasNightLight(productType string) bool {
	return productType != "mini" && productType != "minie"
}

// SetAmbient sets the live night-light colour. The v3 LED shifts hue on dark values and cannot
// report its colour back.
func SetAmbient(productType string, r, g, b uint8) (Command, error) {
	if !HasNightLight(productType) {
		return Command{}, fmt.Errorf("%s: %w", productType, ErrNoNightLight)
	}
	return Command{Name: "ambients/set", payload: struct {
		R uint8 `json:"r"`
		G uint8 `json:"g"`
		B uint8 `json:"b"`
	}{r, g, b}}, nil
}
