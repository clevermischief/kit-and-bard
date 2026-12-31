package server

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
)

const playerEventHistory = 128

type playerEvent struct {
	id, kind, data string
}

// PlayerEvents is the household's bounded snapshot broker. Published JSON is
// immutable: neither caller mutation nor slow HTTP writes can hold its lock.
type PlayerEvents struct {
	mu      sync.Mutex
	epoch   string
	serial  uint64
	latest  playerEvent
	history []playerEvent
	clients map[*playerSubscription]struct{}
	closed  bool
	// arrivals counts every stream a browser opens; dropped counts
	// coalesced/skipped frames when a subscriber queue is full.
	arrivals uint64
	dropped  uint64
}

type playerSubscription struct {
	queue chan playerEvent
	done  chan struct{}
}

// NewPlayerEvents requires a fresh random process identifier so IDs from a
// previous server instance always fall back to the current full snapshot.
func NewPlayerEvents(epoch string) (*PlayerEvents, error) {
	if len(epoch) < 8 || len(epoch) > 64 || strings.ContainsAny(epoch, "\r\n:") {
		return nil, errors.New("invalid player event epoch")
	}
	b := &PlayerEvents{epoch: epoch, clients: make(map[*playerSubscription]struct{})}
	b.Publish(PlayerList{Status: "unavailable", Players: []PlayerView{}})
	return b, nil
}

// Publish does no browser I/O. Every event is a complete replacement snapshot;
// overflowing a tab's 32 slots coalesces its queue to the newest full snapshot.
func (b *PlayerEvents) Publish(fleet PlayerList) {
	b.publish(fleet, false)
}

// Replace discards older visibility/name projections from resume history and
// pending tab queues after a committed preference change.
func (b *PlayerEvents) Replace(fleet PlayerList) {
	b.publish(fleet, true)
}

func (b *PlayerEvents) publish(fleet PlayerList, replace bool) {
	data, err := json.Marshal(fleet)
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || (!replace && string(data) == b.latest.data) {
		return
	}
	b.serial++
	event := playerEvent{b.epoch + ":" + strconv.FormatUint(b.serial, 10), "snapshot", string(data)}
	b.latest = event
	if replace || fleet.Status != "ready" {
		b.history = nil // Never resume private frames across a broken sign-in.
	}
	b.history = append(b.history, event)
	if len(b.history) > playerEventHistory {
		b.history = append([]playerEvent(nil), b.history[len(b.history)-playerEventHistory:]...)
	}
	for client := range b.clients {
		if replace {
			clearPlayerQueue(client.queue)
		}
		b.dropped += enqueueSnapshot(client.queue, event)
	}
}

// Dropped reports how many SSE frames were dropped or coalesced due to slow subscribers.
func (b *PlayerEvents) Dropped() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped
}

func clearPlayerQueue(queue chan playerEvent) {
	for {
		select {
		case <-queue:
		default:
			return
		}
	}
}

func enqueueSnapshot(queue chan playerEvent, event playerEvent) uint64 {
	select {
	case queue <- event:
		return 0
	default:
	}
	var dropped uint64
	for {
		select {
		case <-queue:
			dropped++
		default:
			queue <- event // The broker is the only sender, under its mutex.
			return dropped
		}
	}
}

// Current returns an independently decoded copy for the REST endpoint.
func (b *PlayerEvents) Current() PlayerList {
	b.mu.Lock()
	data := b.latest.data
	b.mu.Unlock()
	var fleet PlayerList
	_ = json.Unmarshal([]byte(data), &fleet)
	return fleet
}

func (b *PlayerEvents) subscribe(last string) (*playerSubscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || len(b.clients) >= 64 {
		return nil, errors.New("player stream unavailable")
	}
	client := &playerSubscription{queue: make(chan playerEvent, 32), done: make(chan struct{})}
	b.clients[client] = struct{}{}
	b.arrivals++
	start := -1
	for i, event := range b.history {
		if event.id == last {
			start = i + 1
		}
	}
	if start < 0 || start == len(b.history) || len(b.history)-start > cap(client.queue) {
		client.queue <- b.latest
	} else {
		for _, event := range b.history[start:] {
			client.queue <- event
		}
	}
	return client, nil
}

// Watching reports whether any browser holds the player stream (the Players and
// Routines pages open it), and how many streams have been opened so far. While
// it is watched, quiet players are asked for news.
func (b *PlayerEvents) Watching() (bool, uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.clients) > 0, b.arrivals
}

func (b *PlayerEvents) unsubscribe(client *playerSubscription) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.clients, client)
}

// Close tells connected tabs to reconnect, then releases every stream. The
// application calls it before http.Server.Shutdown to avoid idle SSE deadlock.
func (b *PlayerEvents) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for client := range b.clients {
		close(client.done)
	}
}
