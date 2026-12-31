package notify

import "time"

// streamRepeat is how long one routine's alert for one card is not repeated: a routine on
// three players, or run again, sends it once. The next evening alerts again if still down.
const streamRepeat = time.Hour

// maxStreamAlerts bounds the dedupe memory; past it, further alerts wait for it to empty.
const maxStreamAlerts = 200

// StreamDown queues the alert that a routine's stream card did not answer the server check
// as the routine started it. The routine played it anyway. It never blocks.
func (s *Service) StreamDown(routine, card string) {
	key := EventRoutineStream + "\x00" + routine + "\x00" + card
	now := s.opts.Now()
	s.mu.Lock()
	for sent, at := range s.streams {
		if now.Sub(at) >= streamRepeat {
			delete(s.streams, sent)
		}
	}
	if _, recent := s.streams[key]; recent || len(s.streams) >= maxStreamAlerts {
		s.mu.Unlock()
		return
	}
	s.streams[key] = now
	s.mu.Unlock()
	if card == "" {
		card = s.text.Text("notify_stream_untitled")
	}
	s.Notify(Message{Event: EventRoutineStream, Key: key, Priority: 4, Title: s.text.Text("notify_stream_title"),
		Body: s.text.Text("notify_stream_body", "routine", routine, "card", card)})
}
