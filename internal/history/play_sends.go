package history

import (
	"context"

	"kitandbard/internal/actor"
)

type PlaySend struct {
	ID                string `json:"-"`
	PlayerID          string `json:"player_id"`
	CardID            string `json:"card_id"`
	SentAt            int64  `json:"sent_at"`
	RecordingRevision int64  `json:"-"`
	PlayerName        string `json:"player_name"`
	CardTitle         string `json:"card_title"`
	Matched           bool   `json:"matched"`
}

type activityWriter interface {
	SaveHistoryActivity(context.Context, []Entry, []PlaySend, int64) error
}

func (s *Service) RecordPlaySend(send actor.PlaySend) {
	s.mu.Lock()
	defer s.mu.Unlock()
	policy := s.recording[send.PlayerID]
	if policy.paused || send.SentAt <= policy.after || len(s.sends) >= 8192 {
		return
	}
	s.sends[send.ID] = PlaySend{ID: send.ID, CardID: send.CardID, PlayerID: send.PlayerID,
		SentAt: send.SentAt, RecordingRevision: policy.revision}
	s.rememberClaim(send.ID, send.Listener, send.SentAt)
}

func (s *Service) saveActivity(ctx context.Context, entries []Entry, sends []PlaySend, cutoff int64) error {
	if writer, ok := s.repository.(activityWriter); ok {
		return writer.SaveHistoryActivity(ctx, entries, sends, cutoff)
	}
	return s.repository.SaveHistory(ctx, entries, cutoff)
}
