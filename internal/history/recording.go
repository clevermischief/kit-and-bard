package history

import "kitandbard/internal/players"

type recordingPolicy struct {
	paused   bool
	revision int64
	after    int64
}

// SetRecording receives committed preferences before the HTTP save returns.
// It never performs I/O. Revision guards also reject a Flush copy already in flight.
func (s *Service) SetRecording(records []players.Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, record := range records {
		previous, known := s.recording[record.ID]
		if known && previous.paused == record.HistoryPaused && previous.revision == record.HistoryRevision {
			continue
		}
		policy := recordingPolicy{paused: record.HistoryPaused, revision: record.HistoryRevision}
		if known || policy.paused {
			policy.after = s.now().UnixMilli()
			delete(s.states, record.ID)
		}
		s.recording[record.ID] = policy
		s.resetPending(record.ID, policy, known)
	}
}

func (s *Service) resetPending(player string, policy recordingPolicy, changed bool) {
	for id, send := range s.sends {
		if send.PlayerID == player && (changed || policy.paused) {
			delete(s.sends, id)
		}
	}
	for id, entry := range s.dirty {
		if entry.PlayerID != player {
			continue
		}
		if changed || policy.paused {
			delete(s.dirty, id)
		} else {
			// Startup gaps use the current durable recording generation.
			entry.RecordingRevision = policy.revision
			s.dirty[id] = entry
		}
	}
}

func (s *Service) queueChanges(player string, next playerState, changes []Entry) {
	s.states[player] = next
	for _, entry := range changes {
		entry.RecordingRevision = s.recording[player].revision
		s.dirty[entry.ID] = entry
	}
}
