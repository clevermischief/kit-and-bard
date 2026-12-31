package streamwatch

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"kitandbard/internal/yoto"
)

// PlaysKey is the settings row holding when each stream track last played.
const PlaysKey = "stream_plays"

const maxPlays = 500

// Plays records when a player was last seen streaming each stream track: the player's own
// confirmation that it could reach the stream, which outranks a server check. A failed
// play is not recorded yet; how a player reports one is unknown.
type Plays struct {
	opts PlayOptions
	mu   sync.Mutex
	seen map[playKey]time.Time
	// live is the play each player was last confirmed in, so a play is written once.
	live  map[string]livePlay
	write sync.Mutex
}

type PlayOptions struct {
	Repository Repository
	Now        func() time.Time
	Logger     *slog.Logger
}

type playKey struct{ card, chapter, track string }

type livePlay struct {
	key   playKey
	since time.Time
}

type storedPlay struct {
	Card    string `json:"card"`
	Chapter string `json:"chapter"`
	Track   string `json:"track"`
	At      int64  `json:"at"`
}

func NewPlays(ctx context.Context, opts PlayOptions) (*Plays, error) {
	if opts.Repository == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("stream plays need a repository, a clock and a logger")
	}
	p := &Plays{opts: opts, seen: map[playKey]time.Time{}, live: map[string]livePlay{}}
	raw, found, err := opts.Repository.Setting(ctx, PlaysKey)
	if err != nil {
		return nil, err
	}
	var stored []storedPlay
	if found && json.Unmarshal(raw, &stored) == nil {
		for _, play := range stored {
			key := playKey{play.Card, play.Chapter, play.Track}
			if validPlay(key) && play.At > 0 && len(p.seen) < maxPlays {
				p.seen[key] = time.UnixMilli(play.At)
			}
		}
	}
	return p, nil
}

func validPlay(key playKey) bool {
	return yoto.ValidCardID(key.card) && key.chapter != "" && key.track != "" && len(key.chapter) <= 128 && len(key.track) <= 128
}

// Last is when a player was last seen streaming the track, or zero.
func (p *Plays) Last(card, chapter, track string) time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seen[playKey{card, chapter, track}]
}

// Observe records each newly confirmed play. A play is confirmed once the player reports
// streaming the track; it is saved once per play, not on every report.
func (p *Plays) Observe(ctx context.Context, players []Observation) {
	now := p.opts.Now()
	changed := false
	p.mu.Lock()
	for _, player := range players {
		key := playKey{player.CardID, player.ChapterKey, player.TrackKey}
		if !player.Online || !player.Stream || player.StreamingSince.IsZero() || !validPlay(key) {
			delete(p.live, player.PlayerID)
			continue
		}
		current := livePlay{key: key, since: player.StreamingSince}
		if p.live[player.PlayerID] == current {
			continue
		}
		p.live[player.PlayerID] = current
		p.seen[key] = now
		changed = true
	}
	p.mu.Unlock()
	if changed {
		go p.save(context.WithoutCancel(ctx))
	}
}

// snapshotLocked keeps the most recent maxPlays plays.
func (p *Plays) snapshotLocked() []storedPlay {
	plays := make([]storedPlay, 0, len(p.seen))
	for key, at := range p.seen {
		plays = append(plays, storedPlay{Card: key.card, Chapter: key.chapter, Track: key.track, At: at.UnixMilli()})
	}
	sort.Slice(plays, func(i, j int) bool { return plays[i].At > plays[j].At })
	if len(plays) > maxPlays {
		for _, old := range plays[maxPlays:] {
			delete(p.seen, playKey{old.Card, old.Chapter, old.Track})
		}
		plays = plays[:maxPlays]
	}
	return plays
}

// save writes the latest plays; saves are serialised, so the last one written is current.
func (p *Plays) save(ctx context.Context) {
	p.write.Lock()
	defer p.write.Unlock()
	p.mu.Lock()
	plays := p.snapshotLocked()
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := json.Marshal(plays)
	if err == nil {
		err = p.opts.Repository.PutSetting(ctx, PlaysKey, raw)
	}
	if err != nil {
		p.opts.Logger.WarnContext(ctx, "stream play could not be saved")
	}
}
