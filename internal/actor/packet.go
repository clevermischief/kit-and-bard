package actor

import (
	"bytes"
	"encoding/json"
	"errors"

	"kitandbard/internal/yoto"
)

// Packet is decoded and validated before it can promote a player online.
// Response acknowledgements are connectivity evidence only, never command proof.
type Packet struct {
	// Retained is supplied by the transport, never inferred from payload JSON.
	// Old broker-retained state must not establish fresh presence on reconnect.
	Retained bool
	kind     yoto.Topic
	status   statusUpdate
	events   yoto.Events
}

// statusUpdate preserves field absence. The discovery CLI's full Status struct
// intentionally uses plain ints and must not turn a missing battery into 0% here.
type statusUpdate struct {
	Model      *string `json:"productType"`
	Firmware   *string `json:"fwVersion"`
	Battery    *int    `json:"batteryLevel"`
	Charging   *int    `json:"charging"`
	Card       *string `json:"activeCard"`
	Presence   *int    `json:"cardInserted"`
	Playback   *int    `json:"playingStatus"`
	UserVolume *int    `json:"userVolume"`
	// Day is 1 in day mode and 0 in night mode, from the player's own day and night times.
	Day *int `json:"day"`
	// Headphones, night light and display settings, read into Power.
	powerStatus
}

// Decode rejects malformed/oversized messages without returning raw payloads or
// decoder text that could contain credentials echoed in a response body.
func Decode(topic yoto.Topic, payload []byte) (Packet, error) {
	p := Packet{kind: topic}
	if len(payload) > 64*1024 || len(bytes.TrimSpace(payload)) == 0 {
		return Packet{}, errors.New("invalid player packet")
	}
	var err error
	switch topic {
	case yoto.TopicStatus:
		var wrap struct {
			Status *statusUpdate `json:"status"`
		}
		err = json.Unmarshal(payload, &wrap)
		if err == nil && wrap.Status != nil {
			p.status = *wrap.Status
		} else {
			err = errors.New("missing status")
		}
	case yoto.TopicEvents:
		if bytes.Equal(bytes.TrimSpace(payload), []byte("null")) {
			err = errors.New("null event")
		} else {
			p.events, err = yoto.DecodeEvents(payload)
		}
	case yoto.TopicResponse:
		_, err = yoto.DecodeResponse(payload)
	default:
		err = errors.New("unsupported topic")
	}
	if err != nil {
		return Packet{}, errors.New("invalid player packet")
	}
	if !boundedPacket(p) {
		return Packet{}, errors.New("invalid player packet")
	}
	return p, nil
}

func boundedPacket(p Packet) bool {
	if p.events.CardUpdatedAt != nil && !yoto.ValidCardVersion(*p.events.CardUpdatedAt) {
		return false
	}
	for _, value := range []*string{p.status.Model, p.status.Firmware, p.status.Card, p.events.CardID,
		p.events.ChapterKey, p.events.ChapterTitle, p.events.TrackKey, p.events.TrackTitle, p.events.PlaybackStatus} {
		if value != nil && len(*value) > 512 {
			return false
		}
	}
	return true
}
