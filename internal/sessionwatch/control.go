package sessionwatch

import (
	"context"
	"errors"
	"math"
	"slices"

	"kitandbard/internal/services"
)

// ErrNotOffered is a command the session on a player's tile does not take now, or a player
// whose tile shows no session.
var ErrNotOffered = errors.New("the player's session does not take that command now")

// Command sends a person's command to the session a player's tile shows. Only a
// command the session lists now is sent. The service is read again at once, so the tile
// shows where the session went without waiting for the next round: a command's answer
// carries no position. A change of speed answers what the player confirmed and offers.
func (w *Watcher) Command(ctx context.Context, player string, in services.Command) (services.Speeds, error) {
	w.mu.Lock()
	current, ok := w.shown[player]
	w.mu.Unlock()
	if !ok || !slices.Contains(current.Controls, in.Name) {
		return services.Speeds{}, ErrNotOffered
	}
	speeds, err := w.opts.Services.Command(ctx, current.at.connection, current.at.session, in)
	if err != nil {
		return services.Speeds{}, err
	}
	if in.Name == services.ControlRate {
		w.mu.Lock()
		if showing(w.shown, current.at) {
			w.speeds[current.at] = speeds
		}
		w.mu.Unlock()
		w.opts.Changed()
	}
	select {
	case w.wake <- struct{}{}:
	default:
	}
	return speeds, nil
}

// showing reports whether a session is on any player's tile.
func showing(found map[string]shown, key sessionKey) bool {
	for _, s := range found {
		if s.at == key {
			return true
		}
	}
	return false
}

// usualRates are the speeds offered before a player has said what it takes, and the ones
// drawn from a range it gave. Every player the household uses takes these.
func usualRates() []float64 { return []float64{0.75, 1, 1.25, 1.5, 2} }

// rangeRates are the speeds drawn from a range: the common ones that fall inside it and on
// its steps.
func rangeRates() []float64 { return []float64{0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3} }

// RateChoices are the speeds a parent may pick for a session that takes one: those the
// player offered at the last change, or the usual ones before it has said. The speed it
// plays at now is always among them.
func (p Playing) RateChoices() []float64 {
	if !slices.Contains(p.Controls, services.ControlRate) {
		return nil
	}
	choices := usualRates()
	if s := p.Speeds; s != nil && len(s.Rates) > 0 {
		choices = slices.Clone(s.Rates)
	} else if s != nil && s.Max > 0 {
		choices = slices.DeleteFunc(rangeRates(), func(rate float64) bool { return !inRange(*s, rate) })
	}
	if p.Rate > 0 && !slices.Contains(choices, p.Rate) {
		choices = append(choices, p.Rate)
	}
	slices.Sort(choices)
	return choices
}

func inRange(s services.Speeds, rate float64) bool {
	if rate < s.Min || rate > s.Max {
		return false
	}
	if s.Step <= 0 {
		return true
	}
	steps := (rate - s.Min) / s.Step
	return math.Abs(steps-math.Round(steps)) < 1e-6
}
