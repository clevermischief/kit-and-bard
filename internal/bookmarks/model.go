// Package bookmarks records opt-in, household-wide, observed card positions.
package bookmarks

import (
	"errors"
	"strings"
	"unicode"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

var ErrChanged = errors.New("bookmark changed")
var ErrUnavailable = errors.New("bookmark unavailable")

type Point struct {
	ID           string `json:"id"`
	CardID       string `json:"card_id"`
	PlayerID     string `json:"player_id"`
	PlayerName   string `json:"player_name"`
	ChapterKey   string `json:"chapter_key"`
	TrackKey     string `json:"track_key"`
	ChapterTitle string `json:"chapter_title"`
	TrackTitle   string `json:"track_title"`
	Position     int64  `json:"position"`
	ObservedAt   int64  `json:"observed_at"`
}

type View struct {
	CardID   string  `json:"card_id"`
	Enabled  bool    `json:"enabled"`
	Revision int64   `json:"revision"`
	Points   []Point `json:"points"`
}

type Change struct {
	CardID        string
	Enabled       bool
	Revision, Now int64
}

func ValidObservation(v actor.Snapshot) bool {
	return v.Connection == "online" && (v.Playback == "playing" || v.Playback == "paused") && v.CardPresence != "alarm" &&
		yoto.ValidCardID(v.CardID) && validKey(v.ChapterKey) && validKey(v.TrackKey) && v.Position != nil &&
		*v.Position >= 0 && *v.Position <= 31536000 && v.PositionObservedAt > 0
}

func validKey(key string) bool {
	return key != "" && len(key) <= 128 && !strings.ContainsFunc(key, unicode.IsControl)
}

// Selection validates saved keys against current content. Unknown/stream tracks
// cannot establish a seek target; no ordinal or track identity is guessed.
func Selection(detail yoto.CardDetail, point *Point) (yoto.CardSelection, error) {
	selection := yoto.CardSelection{CardID: detail.Card.ID, Revision: detail.Revision}
	if point != nil && point.CardID != detail.Card.ID {
		return selection, ErrUnavailable
	}
	if !detail.ContentsAvailable || len(detail.Chapters) == 0 {
		return selection, ErrUnavailable
	}
	chapter, track, seconds := detail.Chapters[0].Key, "", int64(0)
	if len(detail.Chapters[0].Tracks) > 0 {
		track = detail.Chapters[0].Tracks[0].Key
	}
	if point != nil {
		chapter, track, seconds = point.ChapterKey, point.TrackKey, point.Position
	}
	for _, c := range detail.Chapters {
		if c.Key != chapter {
			continue
		}
		for _, t := range c.Tracks {
			if t.Key == track && validSeek(t, seconds) {
				value := int(seconds)
				selection.ChapterKey, selection.TrackKey, selection.SecondsIn = chapter, track, &value
				return selection, nil
			}
		}
	}
	return selection, ErrUnavailable
}

func validSeek(track yoto.CardTrack, seconds int64) bool {
	return validKey(track.Key) && track.Type != "stream" && seconds >= 0 && seconds <= 31536000 &&
		track.Duration != nil && *track.Duration > 0 && seconds < *track.Duration
}
