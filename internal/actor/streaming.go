package actor

import (
	"time"

	"kitandbard/internal/yoto"
)

// StreamResumeWithin is how long a stream may go unheard (a lost connection, the home
// internet down) and still keep its start when the same track is heard streaming again,
// with no pause, stop or end of streaming seen in between. Simple Activity
// keeps such a stream on one row (history.StreamActivityGap).
const StreamResumeWithin = 15 * time.Minute

// streamMark is the last stream heard playing: which track, since when, and when it was
// last heard. clearTrack and Disconnected leave it, so a stream heard again resumes.
type streamMark struct {
	card, chapter, track string
	since, seen          time.Time
}

// applyStreaming records when the player began streaming the current track. A track or
// card change clears it, so elapsed time starts again, unless the same track resumes
// within StreamResumeWithin.
func applyStreaming(s State, u yoto.Events, at time.Time) State {
	if u.Streaming == nil {
		return s
	}
	if !*u.Streaming {
		s.streamSince, s.lastStream = time.Time{}, streamMark{}
	} else if s.streamSince.IsZero() || !fresh(s.streaming, at) || !s.streaming.value {
		s.streamSince = s.resumedStreamSince(at)
	}
	set(&s.streaming, *u.Streaming, at)
	if *u.Streaming {
		s.lastStream = streamMark{card: s.card.value, chapter: s.chapter.value, track: s.track.value, since: s.streamSince, seen: at}
	}
	return s
}

func (s *State) resumedStreamSince(at time.Time) time.Time {
	mark := s.lastStream
	if mark.since.IsZero() || mark.card != s.card.value || mark.chapter != s.chapter.value || mark.track != s.track.value ||
		at.Before(mark.seen) || at.Sub(mark.seen) > StreamResumeWithin {
		return at
	}
	return mark.since
}

func projectStreaming(s State, now time.Time, v Snapshot) Snapshot {
	v.Streaming = current(s.streaming, now)
	if fresh(s.streaming, now) && s.streaming.value && !s.streamSince.IsZero() {
		v.StreamingSince = s.streamSince.UnixMilli()
	}
	return v
}
