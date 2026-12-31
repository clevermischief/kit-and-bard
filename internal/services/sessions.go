package services

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// The playback-sessions profile, major 1: one read of what a service is playing now.
// With the catalog's list of the addresses it made, it says which title, listener and part
// one of the household's stream tracks is really playing.

const (
	maxAddresses = 20000
	maxSessions  = 200
	maxHeardOn   = 64
	maxClock     = 30 * 24 * time.Hour // longer than any title
	maxRate      = 8.0
)

// Address is one address a service made earlier, and what it stands for. The address may be
// a secret: it never prints into a log.
type Address struct {
	ID       string
	Item     string
	URL      string
	Listener string // the listener's id, or "" when the title plays one way for everyone
	Part     int    // counted from 1, or 0 when the address is for the whole title
}

func (Address) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Clock is where a part or a title stood when the session was read. Length is 0 when the
// service did not give one.
type Clock struct {
	Position time.Duration
	Length   time.Duration
}

// Session is one title playing for one listener at a service. Every clock is a baseline:
// where it stood at Read, by this server's own clock, so the two machines' clocks need not
// agree. A reader counts on from there at Rate while the session is not paused.
type Session struct {
	ID        string
	Item      string
	Listener  Listener // empty when the title plays one way for everyone
	HeardOn   []string // the ids of the addresses it is being heard on now
	Paused    bool
	Part      int // the chapter or track the sound is in, counted from 1, or 0
	PartTitle string
	PartClock *Clock // nil when the service gave none
	ItemClock *Clock
	Rate      float64
	Read      time.Time
	Controls  []string // the commands it takes now, for a key with the controls grant
}

// addresses reads every address the service has made for the titles the key may see. One
// that does not follow the contract is left out.
func (c catalog) addresses(ctx context.Context, t target) ([]Address, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodGet, segments: []string{"streams"}})
	if err != nil {
		return nil, err
	}
	var w wireStreams
	if err := decode(data, &w); err != nil {
		return nil, err
	}
	if len(w.Streams) > maxAddresses {
		return nil, Failure{Code: FailAnswer}
	}
	out := make([]Address, 0, len(w.Streams))
	for _, stream := range w.Streams {
		if !validID(stream.ID) || !validID(stream.Item) || !streamAddress(stream.URL) {
			continue
		}
		address := Address{ID: stream.ID, Item: stream.Item, URL: stream.URL}
		if stream.Listener != nil && validID(stream.Listener.ID) {
			address.Listener = stream.Listener.ID
		}
		if stream.Part != nil && stream.Part.Number >= 1 && stream.Part.Number <= maxParts {
			address.Part = stream.Part.Number
		}
		out = append(out, address)
	}
	return out, nil
}

// sessions reads what the service is playing now. read is when the answer arrived.
func (c catalog) sessions(ctx context.Context, t target, read func() time.Time) ([]Session, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodGet, segments: []string{"sessions"}})
	if err != nil {
		return nil, err
	}
	at := read()
	var w wireSessions
	if err := decode(data, &w); err != nil {
		return nil, err
	}
	if len(w.Sessions) > maxSessions {
		return nil, Failure{Code: FailAnswer}
	}
	out := make([]Session, 0, len(w.Sessions))
	for _, raw := range w.Sessions {
		if session, ok := sessionFrom(raw, at); ok {
			out = append(out, session)
		}
	}
	return out, nil
}

// sessionFrom checks and bounds one session. One without a usable id or title is left out.
func sessionFrom(w wireSession, read time.Time) (Session, bool) {
	if !validID(w.ID) || !validID(w.ItemID) || (w.State != "playing" && w.State != "paused") {
		return Session{}, false
	}
	session := Session{ID: w.ID, Item: w.ItemID, Paused: w.State == "paused", Rate: 1, Read: read, HeardOn: []string{}, Controls: controlList(w.Controls)}
	if w.Rate > 0 && w.Rate <= maxRate {
		session.Rate = w.Rate
	}
	if w.Listener != nil && validID(w.Listener.ID) {
		session.Listener = Listener{ID: w.Listener.ID, Label: clip(w.Listener.Label, maxPerson)}
	}
	for _, id := range w.StreamIDs {
		if validID(id) && len(session.HeardOn) < maxHeardOn {
			session.HeardOn = append(session.HeardOn, id)
		}
	}
	if w.Part != nil && w.Part.Number >= 1 && w.Part.Number <= maxParts {
		session.Part, session.PartTitle = w.Part.Number, clip(w.Part.Title, maxTitle)
	}
	session.PartClock, session.ItemClock = clockOf(w.Clocks, "part"), clockOf(w.Clocks, "item")
	return session, true
}

// clockOf is the first usable clock of one scope, or nil.
func clockOf(clocks []wireClock, scope string) *Clock {
	for _, clock := range clocks {
		if read, ok := clockFrom(clock); ok && clock.Scope == scope {
			return &read
		}
	}
	return nil
}

func clockFrom(w wireClock) (Clock, bool) {
	limit := float64(maxClock / time.Millisecond)
	if !(w.PositionMS >= 0 && w.PositionMS <= limit) {
		return Clock{}, false
	}
	clock := Clock{Position: time.Duration(w.PositionMS) * time.Millisecond}
	if w.DurationMS > 0 && w.DurationMS <= limit {
		clock.Length = time.Duration(w.DurationMS) * time.Millisecond
	}
	return clock, true
}

// Addresses lists the addresses a service has made, each with the title, listener and part
// it stands for. A read: it makes nothing at the service.
func (s *Service) Addresses(ctx context.Context, id int64) ([]Address, error) {
	t, err := s.target(ctx, id)
	if err != nil {
		return nil, err
	}
	addresses, err := s.catalog.addresses(ctx, t)
	return addresses, s.note(id, "addresses", err)
}

// Sessions reads what a service is playing now. A service that offers no such report, or
// whose key a person has not yet allowed to see it, is not news: the failure is returned
// and nothing is logged.
func (s *Service) Sessions(ctx context.Context, id int64) ([]Session, error) {
	t, err := s.target(ctx, id)
	if err != nil {
		return nil, err
	}
	sessions, err := s.catalog.sessions(ctx, t, s.now)
	var failure Failure
	if errors.As(err, &failure) && failure.Code == FailGrant {
		return nil, err
	}
	return sessions, s.note(id, "sessions", err)
}
