package server

import (
	"encoding/json"
	"strconv"
)

// PublishRoutine sends a routine event to every tab. It is a change notice, not a
// snapshot: it joins resume history but never replaces the latest snapshot, and a tab
// whose queue is full skips it rather than losing a snapshot. Tabs re-read runs when they
// reconnect.
func (b *PlayerEvents) PublishRoutine(event any) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.serial++
	frame := playerEvent{b.epoch + ":" + strconv.FormatUint(b.serial, 10), "routine", string(data)}
	b.history = append(b.history, frame)
	if len(b.history) > playerEventHistory {
		b.history = append([]playerEvent(nil), b.history[len(b.history)-playerEventHistory:]...)
	}
	for client := range b.clients {
		select {
		case client.queue <- frame:
		default:
		}
	}
}
