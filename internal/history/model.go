// Package history records conservative intervals of observed player playback.
package history

import (
	"time"

	"kitandbard/internal/actor"
)

type Entry struct {
	RecordingRevision   int64  `json:"-"`
	Source              string `json:"source,omitempty"`
	SourceStartedAt     int64  `json:"source_started_at,omitempty"`
	InsertionObservedAt int64  `json:"insertion_observed_at,omitempty"`
	PausedAt            int64  `json:"paused_at,omitempty"`
	ResumedAt           int64  `json:"resumed_at,omitempty"`
	PlaySendID          string `json:"-"`
	ID                  string `json:"id"`
	PlayerID            string `json:"player_id"`
	CardID              string `json:"card_id"`
	ChapterKey          string `json:"chapter_key"`
	TrackKey            string `json:"track_key"`
	ChapterTitle        string `json:"chapter_title"`
	TrackTitle          string `json:"track_title"`
	StartedAt           int64  `json:"started_at"`
	EndedAt             int64  `json:"ended_at"`
	PlayerName          string `json:"player_name"`
	CardTitle           string `json:"card_title"`
	Inspectable         bool   `json:"inspectable"`
	// Book is where a connected service's title was at the play's start and end.
	Book *BookPlace `json:"book_place,omitempty"`
	// Display only, added by the server from kept card data when the page is read;
	// never stored with the entry.
	CoverURL     string `json:"cover_url"`
	IconURL      string `json:"icon_url"`
	ChapterLabel string `json:"chapter_label"`
	// Stream is display metadata. The current library identifies this exact track as a stream.
	Stream bool `json:"stream_track,omitempty"`
}

type Filter struct {
	From, To, CursorTime int64
	Player, CursorID     string
	Search               string
}

type Page struct {
	Entries []Entry `json:"entries"`
	Next    string  `json:"next"`
}

type playerState struct {
	entry    Entry
	last     int64
	gap      bool
	playing  bool
	paused   bool
	position *int64
}

// PlayResumeWithin is how long a play may go unknown (the player quiet, offline for a moment,
// or a report that says neither playing nor stopped) and still go on as the same play when
// the player next says it is playing the same track from the same start. The player
// is asked at once when its playing turns unknown, so most doubts settle in seconds.
const PlayResumeWithin = 3 * time.Minute

// advance never extrapolates to wall-clock time. A repeated snapshot or an ACK
// cannot add listening time. An unknown spell leaves the play open: the same play heard
// again within PlayResumeWithin goes on, and its time counts; anything else, or a longer
// spell, ends it where it was last heard playing. Position rewinds split plays.
func advance(previous playerState, v actor.Snapshot, id string) (playerState, []Entry) {
	at := v.PlaybackObservedAt
	if v.Connection != "online" || at == 0 || v.Playback == "unknown" || v.Playback == "playing" && v.CardID == "" {
		return previous, nil
	}
	if at <= previous.last {
		return acceptLateSource(previous, v)
	}
	if previous.last > 0 && at-previous.last >= PlayResumeWithin.Milliseconds() {
		previous.gap = true
	}
	var changes []Entry
	playing := v.Playback == "playing" && v.CardPresence != "alarm"
	if playing {
		previous.entry = updatePlay(previous, v, id, at)
		changes = append(changes, previous.entry)
	} else if v.Playback == "paused" && previous.playing && previous.entry.CardID == v.CardID {
		previous.entry.PausedAt = at
		changes = append(changes, previous.entry)
	}
	previous.last, previous.gap, previous.playing = at, false, playing
	previous.paused = v.Playback == "paused" && previous.entry.CardID == v.CardID
	previous.position = v.Position
	return previous, changes
}

func updatePlay(previous playerState, v actor.Snapshot, id string, at int64) Entry {
	entry := previous.entry
	if !continuous(previous, v) {
		entry = Entry{ID: id, PlayerID: v.Player.ID, CardID: v.CardID, ChapterKey: v.ChapterKey, TrackKey: v.TrackKey, StartedAt: at}
		if !previous.gap && previous.entry.PausedAt > 0 && previous.paused &&
			previous.entry.CardID == v.CardID && previous.entry.SourceStartedAt == v.PlaybackStartedAt {
			entry.ResumedAt = at
		}
	}
	entry = withPlaybackSource(entry, v)
	entry.EndedAt = at
	if v.ChapterTitle != "" {
		entry.ChapterTitle = v.ChapterTitle
	}
	if v.TrackTitle != "" {
		entry.TrackTitle = v.TrackTitle
	}
	return entry
}

func continuous(previous playerState, v actor.Snapshot) bool {
	rewound := previous.position != nil && v.Position != nil && *v.Position < *previous.position
	return previous.playing && !previous.gap && !rewound &&
		(previous.entry.SourceStartedAt == 0 || v.PlaybackStartedAt == 0 || previous.entry.SourceStartedAt == v.PlaybackStartedAt) && previous.entry.CardID == v.CardID && previous.entry.ChapterKey == v.ChapterKey && previous.entry.TrackKey == v.TrackKey
}

func withPlaybackSource(e Entry, v actor.Snapshot) Entry {
	if v.PlaybackSource != "" {
		e.Source, e.PlaySendID = v.PlaybackSource, v.PlaySendID
	}
	if v.PlaybackStartedAt != 0 {
		e.SourceStartedAt = v.PlaybackStartedAt
	}
	if v.InsertionObservedAt != 0 {
		e.InsertionObservedAt = v.InsertionObservedAt
	}
	return e
}

func acceptLateSource(previous playerState, v actor.Snapshot) (playerState, []Entry) {
	if v.PlaybackObservedAt != previous.last || !previous.playing || previous.entry.CardID != v.CardID ||
		previous.entry.SourceStartedAt != v.PlaybackStartedAt {
		return previous, nil
	}
	updated := withPlaybackSource(previous.entry, v)
	if updated == previous.entry {
		return previous, nil
	}
	previous.entry = updated
	return previous, []Entry{updated}
}

// missing ends continuity: the next report starts a new play.
func missing(previous playerState) playerState {
	previous.playing, previous.paused, previous.gap = false, false, true
	return previous
}
