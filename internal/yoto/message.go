// Package yoto holds the Yoto protocol types: MQTT messages, commands, and the REST client.
//
// Fields marked "undecoded" are preserved as reported when hardware semantics are not yet settled.
package yoto

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Topic is the part of an MQTT topic after "device/{id}/".
type Topic string

// Topics a player publishes. Status is only sent on request; events arrive every 5 s while playing.
const (
	TopicEvents   Topic = "data/events"
	TopicStatus   Topic = "data/status"
	TopicResponse Topic = "response"
)

// CardInserted values seen on a minie.
const (
	CardNone     = 0
	CardPhysical = 1
	CardRemote   = 2
	CardAlarm    = 4 // an alarm's sound is playing
)

// PlayingStatus values seen so far. Others may exist.
const (
	PlayingStopped = 0 // paused or stopped
	PlayingStream  = 2 // a stream card starting or playing; its events say playing
	PlayingActive  = 5
)

// Status is a data/status payload. A player sends every field on each status, except that
// TempRaw and NightlightMode are only reported by players with that hardware (seen on v3).
type Status struct {
	StatusVersion   int    `json:"statusVersion"`
	FirmwareVersion string `json:"fwVersion"`
	ProductType     string `json:"productType"` // "v3", "mini", "minie", ...
	BatteryLevel    int    `json:"batteryLevel"`
	Charging        int    `json:"charging"`
	FreeDiskKB      int64  `json:"freeDisk"`
	ShutdownTimeout int    `json:"shutdownTimeout"` // seconds
	ActiveCard      string `json:"activeCard"`      // "none" when empty
	CardInserted    int    `json:"cardInserted"`
	PlayingStatus   int    `json:"playingStatus"`
	Volume          int    `json:"volume"`     // 0-100 output level, after the speaker's curve
	UserVolume      int    `json:"userVolume"` // 0-100, the volume step as a percent
	TimeFormat      string `json:"timeFormat"` // "12" or "24"
	Day             int    `json:"day"`        // 1 day mode, 0 night mode; -1 seen once, undecoded

	// Hardware fields (decoded on a minie).
	ALS            int     `json:"als"`            // ambient light; always 0 on a minie
	Headphones     int     `json:"headphones"`     // 1 while wired headphones are in
	BluetoothHP    int     `json:"bluetoothHp"`    // 1 while Bluetooth headphones are connected
	DBatTimeout    int     `json:"dbatTimeout"`    // display dim timeout, seconds
	DayBright      int     `json:"dayBright"`      // undecoded scale: 0-100 on a minie, 255 seen on a v3
	NightBright    int     `json:"nightBright"`    // same scale as DayBright
	DNowBrightness int     `json:"dnowBrightness"` // current display brightness; 0 when off
	TempRaw        *string `json:"temp,omitempty"` // e.g. "1083:21:341"
	NightlightMode *string `json:"nightlightMode,omitempty"`
}

// Events is a data/events payload. A player sends only some fields in each message,
// so every field is optional; consumers merge events into the last known state.
type Events struct {
	CardID           *string `json:"cardId,omitempty"` // "none" when empty
	CardUpdatedAt    *string `json:"cardUpdatedAt,omitempty"`
	ChapterKey       *string `json:"chapterKey,omitempty"`
	ChapterTitle     *string `json:"chapterTitle,omitempty"`
	TrackKey         *string `json:"trackKey,omitempty"`
	TrackTitle       *string `json:"trackTitle,omitempty"`
	TrackLength      *int    `json:"trackLength,omitempty"` // seconds
	Position         *int    `json:"position,omitempty"`    // seconds
	PlaybackStatus   *string `json:"playbackStatus,omitempty"`
	Source           *string `json:"source,omitempty"` // "card", "remote", "button"
	Volume           *int    `json:"volume,omitempty"` // 0-VolumeMax
	VolumeMax        *int    `json:"volumeMax,omitempty"`
	SleepTimerActive *bool   `json:"sleepTimerActive,omitempty"`
	SleepTimerLeft   *int    `json:"sleepTimerSeconds,omitempty"` // seconds; only while a timer runs
	RequestID        *string `json:"requestId,omitempty"`         // echoes the official app's card-play
	RepeatAll        *bool   `json:"repeatAll,omitempty"`
	Streaming        *bool   `json:"streaming,omitempty"`
	PlaybackWait     *bool   `json:"playbackWait,omitempty"`
	EventUTC         *int64  `json:"eventUtc,omitempty"`
}

// Response is a response payload: one acknowledgement per command name ("card-play": "OK")
// plus the request body the player echoes back.
type Response struct {
	Acks        map[string]string
	RequestBody string
}

// AckOK is the acknowledgement value for a command the player accepted.
const AckOK = "OK"

var errNoStatus = errors.New(`missing "status" object`)

// DecodeStatus decodes a data/status payload, which wraps the fields in a "status" object.
func DecodeStatus(payload []byte) (Status, error) {
	var wrap struct {
		Status *Status `json:"status"`
	}
	if err := json.Unmarshal(payload, &wrap); err != nil {
		return Status{}, fmt.Errorf("decode status: %w", err)
	}
	if wrap.Status == nil {
		return Status{}, fmt.Errorf("decode status: %w", errNoStatus)
	}
	return *wrap.Status, nil
}

// DecodeEvents decodes a data/events payload.
func DecodeEvents(payload []byte) (Events, error) {
	var ev Events
	if err := json.Unmarshal(payload, &ev); err != nil {
		return Events{}, fmt.Errorf("decode events: %w", err)
	}
	return ev, nil
}

// DecodeResponse decodes a response payload.
func DecodeResponse(payload []byte) (Response, error) {
	var wrap struct {
		Status map[string]string `json:"status"`
	}
	if err := json.Unmarshal(payload, &wrap); err != nil {
		return Response{}, fmt.Errorf("decode response: %w", err)
	}
	if wrap.Status == nil {
		return Response{}, fmt.Errorf("decode response: %w", errNoStatus)
	}
	body := wrap.Status["req_body"]
	delete(wrap.Status, "req_body")
	return Response{Acks: wrap.Status, RequestBody: body}, nil
}
