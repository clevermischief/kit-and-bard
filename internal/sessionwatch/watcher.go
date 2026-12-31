// Package sessionwatch follows what a connected service is playing on the household's
// players. While a player plays a stream track whose address a connected service
// made, it reads that service's listening sessions, keeps the matching one for the player's
// tile, and moves the player on when the sound has passed into a later part than the
// address the player is on.
package sessionwatch

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/reqid"
	"kitandbard/internal/services"
	"kitandbard/internal/streamwatch"
	"kitandbard/internal/yoto"
)

const (
	// every is how often a service is read while one of the players plays its address.
	every = 5 * time.Second
	// idle is how long the watcher rests when no player plays a stream.
	idle = time.Minute
	// afterPart is how soon after a part is due to end the service is read again.
	afterPart = 700 * time.Millisecond
	// drift is how far a new reading may differ from the one shown before the tile is redrawn.
	drift = 1500 * time.Millisecond
	// roundTimeout bounds one round of reads and commands.
	roundTimeout = 30 * time.Second
)

// Services is what the watcher asks of the connected services.
type Services interface {
	Connections(context.Context) ([]services.Connection, error)
	Addresses(context.Context, int64) ([]services.Address, error)
	Sessions(context.Context, int64) ([]services.Session, error)
	Command(context.Context, int64, string, services.Command) (services.Speeds, error)
}

// Library reads the household's saved cards. No address ever comes from a request.
type Library interface {
	Sources(ctx context.Context, card string) (yoto.CardSources, error)
	Detail(ctx context.Context, card string) (yoto.CardDetail, error)
	ValidateSelection(ctx context.Context, selection yoto.CardSelection) error
}

// Commander sends a guarded player command.
type Commander func(context.Context, string, actor.ControlRequest) error

type Options struct {
	Services Services
	Library  Library
	Commands Commander
	// Changed is called when what a player's tile shows has changed.
	Changed func()
	// Heard, when set, is given every reading matched to a player, as it was read: Activity
	// keeps where the title was at a play's start and end. It must not block.
	Heard  func(player, card, chapter, track string, playing Playing)
	Now    func() time.Time
	Logger *slog.Logger
}

// Playing is what a service is playing on one player: a baseline read at Read, counted on
// from there at Rate while it is not paused.
type Playing struct {
	Listener  string
	Part      int
	PartTitle string
	Paused    bool
	Rate      float64
	Read      time.Time
	PartClock *services.Clock
	ItemClock *services.Clock
	// Controls are the commands the session takes now, empty for a key without the
	// controls grant. Speeds is what the player offered at the last change of speed, or nil.
	Controls []string
	Speeds   *services.Speeds
}

// shown is a player's session, the track it was matched on and where to send its commands.
type shown struct {
	Playing
	card, chapter, track string
	at                   sessionKey
}

// sessionKey names one session at one connected service.
type sessionKey struct {
	connection int64
	session    string
}

// Watcher holds no stored state: what it knows is in memory and goes with the process.
type Watcher struct {
	opts    Options
	wake    chan struct{}
	mu      sync.Mutex
	players map[string]streamwatch.Observation // the players playing a stream track now
	shown   map[string]shown
	speeds  map[sessionKey]services.Speeds // what each session's player offered
	// The rest is touched by Run alone.
	indexes map[int64]*index
	moves   map[string]move
}

func New(opts Options) (*Watcher, error) {
	if opts.Services == nil || opts.Library == nil || opts.Commands == nil || opts.Changed == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("the session watcher needs services, the library, commands, a way to redraw, a clock and a logger")
	}
	return &Watcher{opts: opts, wake: make(chan struct{}, 1), players: map[string]streamwatch.Observation{}, shown: map[string]shown{},
		speeds: map[sessionKey]services.Speeds{}, indexes: map[int64]*index{}, moves: map[string]move{}}, nil
}

// Observe keeps the players that are playing a stream track. It is called while the player
// list is being published, so it never calls back into the publisher.
func (w *Watcher) Observe(_ context.Context, players []streamwatch.Observation) {
	next := map[string]streamwatch.Observation{}
	for _, player := range players {
		if player.Online && player.Stream && player.Playing && player.CardID != "" && player.ChapterKey != "" && player.TrackKey != "" {
			next[player.PlayerID] = player
		}
	}
	w.mu.Lock()
	changed := !maps.Equal(w.players, next)
	w.players = next
	w.mu.Unlock()
	if changed {
		select {
		case w.wake <- struct{}{}:
		default:
		}
	}
}

// Get is the session to show on a player that is on this track, or nil. A session matched
// on another card, chapter or track is never shown: the match ends with the track.
func (w *Watcher) Get(player, card, chapter, track string) *Playing {
	w.mu.Lock()
	defer w.mu.Unlock()
	current, ok := w.shown[player]
	if !ok || current.card != card || current.chapter != chapter || current.track != track {
		return nil
	}
	playing := current.Playing
	if speeds, ok := w.speeds[current.at]; ok {
		playing.Speeds = &speeds
	}
	return &playing
}

// Run reads the services while a player plays one of their addresses, until ctx ends.
func (w *Watcher) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-timer.C:
		}
		timer.Reset(w.round(reqid.Job(ctx, "session-watch")))
	}
}

// round reads once and returns how long to wait before the next.
func (w *Watcher) round(ctx context.Context) time.Duration {
	ctx, cancel := context.WithTimeout(ctx, roundTimeout)
	defer cancel()
	now := w.opts.Now()
	players := w.playing()
	if len(players) == 0 {
		w.moves = map[string]move{}
		w.show(map[string]shown{})
		return idle
	}
	next, found := every, map[string]shown{}
	for connection, group := range w.place(ctx, players, now) {
		sessions, ok := w.sessions(ctx, connection, now)
		if !ok {
			continue
		}
		for _, at := range group {
			session, heard := heardOn(sessions, at.address.ID)
			if !heard {
				delete(w.moves, at.player.PlayerID)
				continue
			}
			found[at.player.PlayerID] = shown{Playing: playing(session), card: at.player.CardID, chapter: at.player.ChapterKey, track: at.player.TrackKey,
				at: sessionKey{connection: connection, session: session.ID}}
			if w.opts.Heard != nil {
				w.opts.Heard(at.player.PlayerID, at.player.CardID, at.player.ChapterKey, at.player.TrackKey, playing(session))
			}
			next = min(next, untilPartEnds(session, now), w.follow(ctx, at, session, now))
		}
	}
	w.show(found)
	return next
}

func (w *Watcher) playing() []streamwatch.Observation {
	w.mu.Lock()
	defer w.mu.Unlock()
	players := make([]streamwatch.Observation, 0, len(w.players))
	for _, player := range w.players {
		players = append(players, player)
	}
	return players
}

// show keeps what each player shows and redraws when it changed. A reading that agrees with
// the one already shown is not worth a redraw: the page counts its clocks on by itself.
func (w *Watcher) show(found map[string]shown) {
	w.mu.Lock()
	changed := len(found) != len(w.shown)
	for id, next := range found {
		if before, ok := w.shown[id]; ok && agrees(before, next) {
			found[id] = before
		} else {
			changed = true
		}
	}
	w.shown = found
	for key := range w.speeds {
		if !showing(found, key) {
			delete(w.speeds, key)
		}
	}
	w.mu.Unlock()
	if changed {
		w.opts.Changed()
	}
}

func heardOn(sessions []services.Session, address string) (services.Session, bool) {
	for _, session := range sessions {
		for _, id := range session.HeardOn {
			if id == address {
				return session, true
			}
		}
	}
	return services.Session{}, false
}

func playing(session services.Session) Playing {
	return Playing{Listener: session.Listener.Label, Part: session.Part, PartTitle: session.PartTitle, Paused: session.Paused, Rate: session.Rate,
		Read: session.Read, PartClock: session.PartClock, ItemClock: session.ItemClock, Controls: session.Controls}
}

// standing is where a clock stands at a moment, counted on from when it was read.
func standing(clock *services.Clock, p Playing, now time.Time) time.Duration {
	if clock == nil {
		return 0
	}
	if p.Paused {
		return clock.Position
	}
	return clock.Position + time.Duration(float64(now.Sub(p.Read))*p.Rate)
}

// agrees reports whether a new reading says what the one shown already says: the same part,
// state and lengths, and clocks within drift of where the shown ones have counted on to.
func agrees(before, next shown) bool {
	a, b := before.Playing, next.Playing
	same := sameSession(before, next) && a.Listener == b.Listener && a.Part == b.Part &&
		a.PartTitle == b.PartTitle && a.Paused == b.Paused && a.Rate == b.Rate && length(a.PartClock) == length(b.PartClock) && length(a.ItemClock) == length(b.ItemClock)
	near := func(x, y *services.Clock) bool {
		gap := standing(x, a, b.Read) - standing(y, b, b.Read)
		return (x == nil) == (y == nil) && gap < drift && gap > -drift
	}
	return same && near(a.PartClock, b.PartClock) && near(a.ItemClock, b.ItemClock)
}

// sameSession reports whether two readings are of one session on one track, taking the
// same commands.
func sameSession(before, next shown) bool {
	return before.at == next.at && slices.Equal(before.Controls, next.Controls) && before.card == next.card && before.chapter == next.chapter && before.track == next.track
}

func length(clock *services.Clock) time.Duration {
	if clock == nil {
		return -1
	}
	return clock.Length
}

// untilPartEnds is how long until the part being played is due to end, and a little more:
// the service is read again then, so a change of part is seen within about a second.
func untilPartEnds(session services.Session, now time.Time) time.Duration {
	if session.Paused || session.PartClock == nil || session.PartClock.Length <= 0 || session.Rate <= 0 {
		return every
	}
	left := session.PartClock.Length - standing(session.PartClock, playing(session), now)
	return max(time.Duration(float64(left)/session.Rate)+afterPart, afterPart)
}
