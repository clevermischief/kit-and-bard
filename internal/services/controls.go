package services

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
)

// The transport and rate features of playback-sessions: commands a person
// sends to a session a service is playing. A key may send them once a parent gave it the
// controls grant at the service, and a session lists the ones it takes now.

// The commands a session may list. Any other name a service lists is left out.
const (
	ControlPlay     = "play"
	ControlPause    = "pause"
	ControlSkip     = "skip"
	ControlPrevious = "previous"
	ControlNext     = "next"
	ControlRate     = "rate"
)

// SkipSeconds is the one skip the contract takes, forward or back.
const SkipSeconds = 30

// FailNotOffered is a command the session does not take now (409 on a command).
const FailNotOffered = "not_offered"

const (
	maxControls = 8
	maxRates    = 32
)

func knownControl(name string) bool {
	switch name {
	case ControlPlay, ControlPause, ControlSkip, ControlPrevious, ControlNext, ControlRate:
		return true
	}
	return false
}

// controlList keeps the commands a session lists that this caller knows, once each.
func controlList(values []string) []string {
	out := []string{}
	for _, value := range values {
		if knownControl(value) && len(out) < maxControls && !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	return out
}

// Command is one command to a session: Seconds for a skip, Rate for a speed.
type Command struct {
	Name    string
	Seconds int
	Rate    float64
}

// Speeds is the speed a player confirmed and what it offers: a range (Step 0 when it has
// none) or a list of rates. Both are empty when the player did not say.
type Speeds struct {
	Rate  float64
	Min   float64
	Max   float64
	Step  float64
	Rates []float64
}

// body is the command's JSON body, or ErrInvalid for one the contract does not take.
func (c Command) body() (any, error) {
	switch {
	case c.Name == ControlSkip && (c.Seconds == SkipSeconds || c.Seconds == -SkipSeconds):
		return wireSkip{Seconds: c.Seconds}, nil
	case c.Name == ControlRate && speed(c.Rate):
		return wireRate{Rate: c.Rate}, nil
	case c.Name == ControlPlay || c.Name == ControlPause || c.Name == ControlPrevious || c.Name == ControlNext:
		return struct{}{}, nil
	}
	return nil, ErrInvalid
}

func speed(rate float64) bool { return rate > 0 && rate <= maxRate && !math.IsNaN(rate) }

// command sends one command to a session. A speed answers what the player confirmed; any
// other command answers once the player has taken it, with no position.
func (c catalog) command(ctx context.Context, t target, session string, in Command) (Speeds, error) {
	body, err := in.body()
	if err != nil || !validID(session) {
		return Speeds{}, ErrInvalid
	}
	data, _, err := c.do(ctx, t, call{method: http.MethodPost, segments: []string{"sessions", session, in.Name}, body: body})
	if err != nil {
		return Speeds{}, commandFailure(err)
	}
	if in.Name != ControlRate {
		var w wireDone
		if err := decode(data, &w); err != nil || !w.Done {
			return Speeds{}, Failure{Code: FailAnswer}
		}
		return Speeds{}, nil
	}
	var w wireSpeeds
	if err := decode(data, &w); err != nil || !speed(w.Rate) {
		return Speeds{}, Failure{Code: FailAnswer}
	}
	return speedsFrom(w), nil
}

// speedsFrom keeps what a player offers when it is shaped as the contract says, and the
// confirmed speed always.
func speedsFrom(w wireSpeeds) Speeds {
	out := Speeds{Rate: w.Rate}
	if r := w.Range; r != nil && speed(r.Min) && speed(r.Max) && r.Min <= r.Max && r.Step >= 0 && r.Step <= r.Max-r.Min+1 {
		out.Min, out.Max, out.Step = r.Min, r.Max, r.Step
	}
	for _, rate := range w.Rates {
		if speed(rate) && len(out.Rates) < maxRates && !slices.Contains(out.Rates, rate) {
			out.Rates = append(out.Rates, rate)
		}
	}
	return out
}

// commandFailure names a 409 on a command for what it is there: a command the session does
// not take now.
func commandFailure(err error) error {
	var failure Failure
	if errors.As(err, &failure) && failure.Code == FailListener {
		return Failure{Code: FailNotOffered}
	}
	return err
}

// Command sends a person's command to a session a service is playing. Session ids and
// command names may be logged; the key never is.
func (s *Service) Command(ctx context.Context, id int64, session string, in Command) (Speeds, error) {
	t, err := s.target(ctx, id)
	if err != nil {
		return Speeds{}, err
	}
	speeds, err := s.catalog.command(ctx, t, session, in)
	return speeds, s.note(id, "command_"+in.Name, err)
}
