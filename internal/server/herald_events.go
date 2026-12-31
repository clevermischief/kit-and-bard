package server

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"time"

	"kitandbard/internal/apikey"
)

const heraldEventsPermission = apikey.PermPlayersRead

// HeraldPlayersEvent is a "players" event: the key's players now, and whether it takes
// commands. A "changed" event means the parent edited the key: read the state again.
// A "revoked" event means the link no longer works; the stream then ends.
type HeraldPlayersEvent struct {
	Open    bool           `json:"open"`
	Closed  string         `json:"closed"`
	Status  string         `json:"status"`
	Players []HeraldPlayer `json:"players"`
	// Viewers is how many pages and dashboards have this key open now.
	Viewers int `json:"viewers"`
}

// heraldStream is one open Herald event stream. It re-reads the key at every
// heartbeat, so an edit, pause or revocation reaches the screen within 25 seconds.
type heraldStream struct {
	a          *accountHandlers
	w          http.ResponseWriter
	r          *http.Request
	controller *http.ResponseController
	j          apikey.Key
	covers     map[string]string
	open       bool // as last sent, so a schedule boundary is sent when it passes
	viewers    int  // as last sent, so a page opening or closing elsewhere is sent too
}

func (a *accountHandlers) heraldEvents(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	if a.opts.Players == nil {
		apiError(w, http.StatusServiceUnavailable, "players_unavailable")
		return
	}
	client, err := a.opts.Players.subscribe("")
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "players_unavailable")
		return
	}
	defer a.opts.Players.unsubscribe(client)
	defer a.keyLimits.watching(j.ID)()
	s := &heraldStream{a: a, w: w, r: r, controller: http.NewResponseController(w), j: j}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	if s.write(playerEvent{data: ": connected\n\n"}) != nil {
		return
	}
	s.refreshCovers()
	if s.sendPlayers() != nil {
		return
	}
	s.run(client)
}

func (s *heraldStream) run(client *playerSubscription) {
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-s.r.Context().Done():
			return
		case <-client.done:
			_ = s.write(playerEvent{kind: "server-restarting", data: "{}"})
			return
		case <-heartbeat.C:
			if !s.recheck() {
				return
			}
		case event := <-client.queue:
			if event.kind == "health" {
				continue
			}
			if s.sendPlayers() != nil {
				return
			}
		}
	}
}

// recheck reads the key again with the same secret. It ends the stream when the key
// stopped working, and tells the screen when the parent changed the key.
func (s *heraldStream) recheck() bool {
	j, err := s.a.opts.Keys.Authenticate(s.r.Context(), bearerSecret(s.r), clientIP(s.r))
	// An edit can withdraw access without rotating the key. Apply the same
	// permission and origin checks as a new subscription before sending data.
	denied := err == nil && (!j.Allows(heraldEventsPermission) || !s.a.originAllowed(s.r, j))
	if denied || errors.Is(err, apikey.ErrNotFound) || errors.Is(err, apikey.ErrExpired) {
		_ = s.write(playerEvent{kind: "revoked", data: "{}"})
		return false
	}
	if err != nil {
		return s.write(playerEvent{data: ": keepalive\n\n"}) == nil
	}
	changed := j.Revision != s.j.Revision
	s.j = j
	if s.refreshCovers() || changed {
		return s.write(playerEvent{kind: "changed", data: "{}"}) == nil && s.sendPlayers() == nil
	}
	if s.j.Open(s.a.opts.Now(), s.a.householdLocation()) != s.open || s.a.keyLimits.watchers(s.j.ID) != s.viewers {
		return s.sendPlayers() == nil
	}
	return s.write(playerEvent{data: ": keepalive\n\n"}) == nil
}

func (s *heraldStream) refreshCovers() bool {
	ctx, cancel := context.WithTimeout(s.r.Context(), 5*time.Second)
	defer cancel()
	cards, err := s.a.keyCards(ctx, s.j)
	if err != nil {
		return false
	}
	covers := make(map[string]string, len(cards))
	for _, card := range cards {
		covers[card.ID] = keyCover(card.CoverURL, s.j.ArtPass())
	}
	changed := !maps.Equal(s.covers, covers)
	s.covers = covers
	return changed
}

func (s *heraldStream) sendPlayers() error {
	event := HeraldPlayersEvent{Open: s.j.Open(s.a.opts.Now(), s.a.householdLocation())}
	s.open = event.Open
	if !event.Open {
		event.Closed = "schedule"
		if s.j.Paused {
			event.Closed = "paused"
		}
	}
	event.Status, event.Players = s.a.keyPlayers(s.j, s.covers)
	event.Viewers = s.a.keyLimits.watchers(s.j.ID)
	s.viewers = event.Viewers
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return s.write(playerEvent{kind: "players", data: string(data)})
}

func (s *heraldStream) write(event playerEvent) error {
	return s.a.writeEvent(s.controller, s.w, event)
}
