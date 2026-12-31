package actor

import (
	"time"

	"kitandbard/internal/yoto"
)

func applyEvents(s State, u yoto.Events, at time.Time) State {
	if u.CardID != nil {
		s.changeCard(*u.CardID, at)
		if u.CardUpdatedAt != nil {
			s.cardVersion = *u.CardUpdatedAt
		}
		s.rememberCard(at)
	}
	// source describes what started playback, not the physical slot. It must
	// never upgrade card presence (the v3 capture has conflicting combinations).
	if u.PlaybackStatus != nil {
		s.setEventPlayback(*u.PlaybackStatus, at)
	}
	s.mergeTrack(u, at)
	s = applySleep(s, u, at)
	s = applyStreaming(s, u, at)
	if u.Volume != nil {
		s.volume = reading[int64]{}
		// Events are steps out of 16, independent of the configured volumeMax.
		if *u.Volume >= 0 && *u.Volume <= 16 {
			set(&s.volume, int64(*u.Volume*100/16), at)
		}
	}
	if u.VolumeMax != nil && *u.VolumeMax >= 0 && *u.VolumeMax <= 16 {
		set(&s.volumeMax, int64(*u.VolumeMax), at)
	}
	if eventHasData(u) {
		s.observed = at
	}
	return s
}

func (s *State) setEventPlayback(value string, at time.Time) {
	if value != "playing" && value != "paused" && value != "stopped" {
		value = "unknown"
	}
	set(&s.playback, value, at)
	if value == "paused" || value == "stopped" {
		s.lastStream = streamMark{} // a stream started again later is a new one
	}
}

func eventHasData(u yoto.Events) bool {
	return u.CardID != nil || u.PlaybackStatus != nil || u.Volume != nil || u.ChapterKey != nil || u.TrackKey != nil || u.TrackTitle != nil || u.Position != nil || u.TrackLength != nil || u.ChapterTitle != nil || u.SleepTimerActive != nil || u.SleepTimerLeft != nil
}

func (s *State) mergeTrack(u yoto.Events, at time.Time) {
	if u.ChapterKey != nil {
		if *u.ChapterKey != s.chapter.value || !fresh(s.chapter, at) {
			s.clearTrack()
		}
		set(&s.chapter, *u.ChapterKey, at)
	}
	if u.TrackKey != nil {
		if *u.TrackKey != s.track.value || !fresh(s.track, at) {
			s.trackTitle = reading[string]{}
			s.position, s.duration = reading[int64]{}, reading[int64]{}
			s.streaming, s.streamSince = reading[bool]{}, time.Time{}
		}
		set(&s.track, *u.TrackKey, at)
	}
	if u.ChapterTitle != nil {
		set(&s.chapterTitle, *u.ChapterTitle, at)
	}
	if u.TrackTitle != nil {
		set(&s.trackTitle, *u.TrackTitle, at)
	}
	if u.Position != nil {
		setNonnegative(&s.position, *u.Position, at)
	}
	if u.TrackLength != nil {
		setNonnegative(&s.duration, *u.TrackLength, at)
	}
}

func setNonnegative(dst *reading[int64], value int, at time.Time) {
	*dst = reading[int64]{}
	if value >= 0 {
		set(dst, int64(value), at)
	}
}
