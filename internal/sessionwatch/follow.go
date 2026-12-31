package sessionwatch

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/services"
	"kitandbard/internal/yoto"
)

const (
	// settle is how long after asking a player where it is its answer is waited for. The
	// player answers with its status and then with what it is playing; both are in by then.
	settle = 1500 * time.Millisecond
	// answerWithin is how long a player has to answer before the move is given up.
	answerWithin = 20 * time.Second
	// commandTimeout bounds one command to a player.
	commandTimeout = 10 * time.Second
)

// move is one change of part being followed on one player. There is one attempt for each
// change: a player that does not follow is left alone until the part changes again.
type move struct {
	session string
	part    int
	to      yoto.CardSelection
	asked   time.Time
	from    string // the player's revision when it was asked where it is
	done    bool
}

// follow moves a player on when the sound is in a later part than the address the player
// is on. The service keeps playing throughout, so the move lands inside the part
// already playing. The child's choice wins: the player is first asked where it is,
// and the command is sent only on an answer that still says the same card, chapter and
// track, guarded by that answer's revision. A player is never moved back. It returns how
// soon to look again.
func (w *Watcher) follow(ctx context.Context, at placed, session services.Session, now time.Time) time.Duration {
	id := at.player.PlayerID
	if at.address.Part == 0 || session.Part <= at.address.Part {
		delete(w.moves, id)
		return every
	}
	current, begun := w.moves[id]
	if !begun || current.session != session.ID || current.part != session.Part {
		return w.begin(ctx, at, session, now)
	}
	waited := now.Sub(current.asked)
	switch {
	case current.done:
		return every
	case waited > answerWithin:
		current.done = true
	case waited < settle:
		return settle - waited
	case at.player.Revision == "" || at.player.Revision == current.from:
		return time.Second // no answer yet
	default:
		selection := current.to
		// Navigation, not a Play: the play the household started goes on, with its source.
		err := w.command(ctx, id, actor.ControlRequest{Action: "card_navigate", Revision: at.player.Revision, Start: &selection})
		// A player that reported again in between is tried once more on that report.
		current.done = err == nil || (!errors.Is(err, actor.ErrControlChanged) && !errors.Is(err, actor.ErrControlBusy))
		if err != nil && current.done {
			w.opts.Logger.WarnContext(ctx, "a player was not moved to the part its stream is playing", "reason", err.Error())
		}
	}
	w.moves[id] = current
	return time.Second
}

// begin starts following one change of part: it finds where the player should go and asks
// the player where it is now. What the player last said may be minutes old, because a
// playing stream says little by itself.
func (w *Watcher) begin(ctx context.Context, at placed, session services.Session, now time.Time) time.Duration {
	id := at.player.PlayerID
	selection, ok := w.target(ctx, at, session.Part)
	w.moves[id] = move{session: session.ID, part: session.Part, asked: now, from: at.player.Revision, to: selection, done: !ok}
	if !ok {
		return every
	}
	_ = w.command(ctx, id, actor.ControlRequest{Action: "refresh"})
	return settle
}

// target is the track of the same card that holds the address of the part now playing,
// for the same title and listener. Without exactly one such track nothing is moved.
func (w *Watcher) target(ctx context.Context, at placed, part int) (yoto.CardSelection, bool) {
	found := w.indexes[at.connection]
	if found == nil {
		return yoto.CardSelection{}, false
	}
	want := ""
	for url, address := range found.byURL {
		if address.Item == at.address.Item && address.Listener == at.address.Listener && address.Part == part {
			want = url
		}
	}
	sources, err := w.opts.Library.Sources(ctx, at.player.CardID)
	if want == "" || err != nil {
		return yoto.CardSelection{}, false
	}
	selection, count := yoto.CardSelection{CardID: at.player.CardID}, 0
	for key, source := range sources {
		if source.Stream && source.URL == want && key[1] != "" {
			selection.ChapterKey, selection.TrackKey = key[0], key[1]
			count++
		}
	}
	if count != 1 {
		return yoto.CardSelection{}, false
	}
	detail, err := w.opts.Library.Detail(ctx, at.player.CardID)
	if err != nil {
		return yoto.CardSelection{}, false
	}
	selection.Revision = detail.Revision
	return selection, w.opts.Library.ValidateSelection(ctx, selection) == nil
}

func (w *Watcher) command(ctx context.Context, id string, request actor.ControlRequest) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commandTimeout)
	defer cancel()
	return w.opts.Commands(ctx, id, request)
}
