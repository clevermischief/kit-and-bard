package main

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"kitandbard/internal/routines"
	"kitandbard/internal/sessionwatch"
	"kitandbard/internal/streamwatch"
)

// streamPlaying tells the routines which players are on a stream and which chapter a
// connected service says the sound is in. It sees the players as the stream watchers
// do and reads the session watcher, so nothing is asked of a service for it. The routines
// and the session watcher are built at different times; each is bound when it exists.
type streamPlaying struct {
	sessions atomic.Pointer[sessionwatch.Watcher] // nil without connected services
	poke     atomic.Pointer[func()]
	mu       sync.Mutex
	streams  map[string]streamTrack
}

type streamTrack struct{ card, chapter, track string }

// Observe keeps which players are on a stream track. It is called while the player list is
// being published, so it only notes a change and wakes the routines.
func (s *streamPlaying) Observe(_ context.Context, players []streamwatch.Observation) {
	next, news := make(map[string]streamTrack), false
	s.mu.Lock()
	for _, p := range players {
		if p.Stream {
			at := streamTrack{p.CardID, p.ChapterKey, p.TrackKey}
			next[p.PlayerID] = at
			news = news || s.streams[p.PlayerID] != at
		}
	}
	news = news || len(next) != len(s.streams)
	s.streams = next
	s.mu.Unlock()
	if news {
		s.changed()
	}
}

func (s *streamPlaying) changed() {
	if poke := s.poke.Load(); poke != nil {
		(*poke)()
	}
}

// on reports whether the player is on this stream track, and where the service says it is.
func (s *streamPlaying) on(player, card, chapter, track string) (bool, routines.StreamPart) {
	s.mu.Lock()
	stream := s.streams[player] == streamTrack{card, chapter, track} && card != ""
	s.mu.Unlock()
	sessions := s.sessions.Load()
	if !stream || sessions == nil {
		return stream, routines.StreamPart{}
	}
	return true, partOf(sessions.Get(player, card, chapter, track))
}

// partOf is the chapter of a session as routines read it, empty when the service names none.
func partOf(playing *sessionwatch.Playing) routines.StreamPart {
	if playing == nil || playing.Part <= 0 {
		return routines.StreamPart{}
	}
	part := routines.StreamPart{Number: playing.Part, Rate: playing.Rate, At: playing.Read}
	if playing.Paused {
		part.Rate = 0
	}
	if clock := playing.PartClock; clock != nil {
		part.Position, part.Length = int64(clock.Position/time.Second), int64(clock.Length/time.Second)
	}
	return part
}
