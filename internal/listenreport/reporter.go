package listenreport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"kitandbard/internal/reqid"
	"kitandbard/internal/services"
	"kitandbard/internal/studio"
)

// round is how often waiting stretches are reported and the queue is sent.
const round = 15 * time.Second

// Reporter turns stretches of playing copied cards into reports and sends them.
type Reporter struct {
	opts    Options
	mu      sync.Mutex
	players map[string]*playerTrack // guarded by mu
	pending []stretch               // guarded by mu
}

func New(opts Options) (*Reporter, error) {
	if opts.Store == nil || opts.Copies == nil || opts.Cards == nil || opts.Activity == nil || opts.Sender == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("listening reports need storage, copies, cards, activity, a sender, a clock and a logger")
	}
	return &Reporter{opts: opts, players: map[string]*playerTrack{}}, nil
}

// Run reports and sends until ctx ends.
func (r *Reporter) Run(ctx context.Context) {
	r.opts.Logger.Info("listening reports: started")
	tick := time.NewTicker(round)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			r.Round(reqid.Job(ctx, "listening-reports"))
		}
	}
}

// Round reports the stretches that have settled and sends what is due.
func (r *Reporter) Round(ctx context.Context) {
	now := r.opts.Now()
	if err := r.report(ctx, now); err != nil && ctx.Err() == nil {
		r.opts.Logger.Warn("listening reports: could not queue", "err", err)
	}
	if err := r.send(ctx, now); err != nil && ctx.Err() == nil {
		r.opts.Logger.Warn("listening reports: could not send", "err", err)
	}
}

// settled takes the stretches old enough to report.
func (r *Reporter) settled(now time.Time) []stretch {
	r.mu.Lock()
	defer r.mu.Unlock()
	cutoff := now.Add(-settle).UnixMilli()
	var ready, waiting []stretch
	for _, s := range r.pending {
		if s.ended <= cutoff {
			ready = append(ready, s)
		} else {
			waiting = append(waiting, s)
		}
	}
	r.pending = waiting
	return ready
}

// report turns settled stretches into queued reports. A stretch of a card that holds no
// copied piece, of a service that does not want reports, or with no one to report it for
// is dropped.
func (r *Reporter) report(ctx context.Context, now time.Time) error {
	ready := r.settled(now)
	if len(ready) == 0 {
		return nil
	}
	all, err := r.opts.Store.ReportSettings(ctx)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return nil // no service was ever set up for reports
	}
	settings := map[int64]Settings{}
	for _, s := range all {
		settings[s.Connection] = s
	}
	var queued []Queued
	for _, s := range ready {
		reports, reason, err := r.reportsFor(ctx, s, settings)
		switch {
		case err != nil:
			return err
		case reason == dropUnreadable && now.Sub(time.UnixMilli(s.ended)) < keepTrying:
			if !s.waiting {
				r.opts.Logger.Info("listening reports: waiting for a played card's saved body", "reason", dropUnreadable)
			}
			s.waiting = true
			r.requeue(s) // a card just made may not be in the library yet
		case reason != "":
			r.opts.Logger.Info("listening reports: a stretch was not reported", "reason", reason)
		}
		queued = append(queued, reports...)
	}
	if len(queued) == 0 {
		return nil
	}
	return r.opts.Store.QueueReports(ctx, queued, now)
}

// placed is one end of a stretch on a title's timeline.
type placed struct {
	piece studio.Copied
	at    float64
}

// place finds the copied piece a card's track holds and where a position in it is on the
// title's timeline.
func (r *Reporter) place(ctx context.Context, card, chapter, track string, pos float64) (placed, bool, error) {
	sha, err := r.trackAudio(ctx, card, chapter, track)
	if err != nil || sha == "" {
		return placed{}, false, err
	}
	piece, ok, err := r.opts.Copies.CopiedByAudio(ctx, sha)
	if err != nil || !ok {
		return placed{}, false, err
	}
	return placed{piece: piece, at: min(piece.Start+pos, piece.End)}, true, nil
}

// reportsFor makes a stretch's reports, or says why there are none: a reason class when
// the card holds a copied piece, "" when it holds none and there is nothing to say.
// trackAudio is the reference a card's track holds: from Studio's own record of the card
// first, since the library's saved body may carry playable addresses instead of
// references, then from that body.
func (r *Reporter) trackAudio(ctx context.Context, card, chapter, track string) (string, error) {
	sha, ok, err := r.opts.Copies.CardTrackAudio(ctx, card, chapter, track)
	if err != nil || ok {
		return sha, err
	}
	sources, err := r.opts.Cards.Sources(ctx, card)
	if err != nil {
		return "", errUnreadable // tried again: a card just made may not be in the library yet
	}
	return sources[[2]string{chapter, track}].Audio, nil
}

func (r *Reporter) reportsFor(ctx context.Context, s stretch, settings map[int64]Settings) ([]Queued, string, error) {
	from, ok, err := r.place(ctx, s.card, s.chapter, s.track, s.from)
	switch {
	case errors.Is(err, errUnreadable):
		return nil, dropUnreadable, nil
	case err != nil || !ok:
		return nil, "", err
	}
	set := settings[from.piece.Service]
	switch {
	case !set.Enabled:
		return nil, dropReportsOff, nil
	case s.inferred && !set.Offline:
		return nil, dropOfflineOff, nil
	}
	span, ok, err := r.span(ctx, s, from)
	if errors.Is(err, errUnreadable) {
		return nil, dropUnreadable, nil
	}
	if err != nil || !ok {
		return nil, dropNotOnTimeline, err
	}
	who, reason, err := r.listenersFor(ctx, s, set)
	if err != nil || len(who) == 0 {
		return nil, reason, err
	}
	pieces, err := r.opts.Copies.CopiedOfTitle(ctx, from.piece.Service, from.piece.Item)
	if err != nil {
		return nil, "", err
	}
	return queued(s, span, pieces, who), "", nil
}

// requeue waits a stretch for the next round.
func (r *Reporter) requeue(s stretch) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.emit(s)
}

// span is where a stretch runs on the title's timeline and how much of it was heard.
type span struct {
	from, to placed
	heard    float64
}

// span places a stretch's far end. An inferred stretch is never backwards, never across
// another title, and only stands when the time between the two sightings is at least the
// audio between them (players play at normal speed).
func (r *Reporter) span(ctx context.Context, s stretch, from placed) (span, bool, error) {
	out := span{from: from, to: from}
	if !s.inferred {
		out.to.at = min(from.piece.Start+s.to, from.piece.End)
		out.heard = min(s.heard, max(0, out.to.at-from.at)+2)
		return out, out.to.at > from.at, nil
	}
	to, ok, err := r.place(ctx, s.card, s.toChapter, s.track2, s.to)
	if err != nil || !ok {
		return span{}, false, err
	}
	out.to, out.heard = to, to.at-from.at
	same := to.piece.Service == from.piece.Service && to.piece.Item == from.piece.Item
	return out, same && out.heard > 0 && float64(s.ended-s.started)/1000 >= out.heard, nil
}

// queued is one report for each listener, each with an id made of the stretch and the
// listener, so making it again gives the same id.
func queued(s stretch, sp span, pieces []studio.Copied, who []string) []Queued {
	from, to, heard := sp.from, sp.to, sp.heard
	started, ended := time.UnixMilli(s.started).UTC(), time.UnixMilli(s.ended).UTC()
	if s.inferred {
		started = ended.Add(-time.Duration(heard * float64(time.Second))) // heard at normal speed, up to when it was seen again
	}
	parts, end := finishedParts(pieces, from.at, to.at)
	out := make([]Queued, 0, len(who))
	for _, listener := range who {
		report := services.ListeningReport{ID: reportID(s, listener), Listener: listener, Started: started, Ended: ended, From: from.at, To: to.at,
			Heard: min(heard, ended.Sub(started).Seconds()), FinishedParts: parts, Finished: end > 0 && to.at >= end-2, Inferred: s.inferred}
		out = append(out, Queued{Connection: from.piece.Service, Item: from.piece.Item, Report: report})
	}
	return out
}

// finishedParts are the title's parts whose end lies in the stretch, as far as the copied
// pieces show where parts end: the last part of a piece that is not part way through one.
// end is where the copied title ends.
func finishedParts(pieces []studio.Copied, from, to float64) ([]int, float64) {
	parts, end := []int{}, 0.0
	for _, p := range pieces {
		end = max(end, p.End)
		if len(p.Parts) == 0 || p.End <= from || p.End > to+1 {
			continue
		}
		if last := p.Parts[len(p.Parts)-1]; !slices.Contains(parts, last) && !cutBefore(pieces, p) {
			parts = append(parts, last)
		}
	}
	slices.Sort(parts)
	return parts, end
}

// cutBefore reports whether another piece holding the same last part ends after this one:
// the part goes on past this piece's end.
func cutBefore(pieces []studio.Copied, p studio.Copied) bool {
	last := p.Parts[len(p.Parts)-1]
	return slices.ContainsFunc(pieces, func(o studio.Copied) bool {
		return o.End > p.End && len(o.Parts) > 0 && o.Parts[0] == last
	})
}

func reportID(s stretch, listener string) string {
	sum := sha256.Sum256([]byte(s.player + "\x00" + s.card + "\x00" + s.chapter + "\x00" + s.track + "\x00" + strconv.FormatInt(s.started, 10) +
		"\x00" + strconv.Itoa(s.seq) + "\x00" + strconv.FormatBool(s.inferred) + "\x00" + listener))
	return "kb-" + hex.EncodeToString(sum[:20])
}

// send sends what is due. A report the service took (202, or 200 for one it had) is gone; one
// it refused for good is dropped; the rest wait longer each time, for up to 30 days.
func (r *Reporter) send(ctx context.Context, now time.Time) error {
	if err := r.opts.Store.PruneReports(ctx, now.Add(-keepFor)); err != nil {
		return err
	}
	due, err := r.opts.Store.DueReports(ctx, now, sendBatch)
	if err != nil {
		return err
	}
	for _, q := range due {
		err := r.opts.Sender.ReportListening(ctx, q.Connection, q.Item, q.Report)
		switch {
		case err == nil || refusedForGood(err):
			err = r.opts.Store.DeleteReport(ctx, q.Report.ID)
		default:
			err = r.opts.Store.DelayReport(ctx, q.Report.ID, now.Add(backoff(now.Sub(q.Created))))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// refusedForGood is an answer sending again would not change: the request itself, the
// listener, the grant or the title, or a connection that is gone.
func refusedForGood(err error) bool {
	var failure services.Failure
	if errors.As(err, &failure) {
		switch failure.Code {
		case services.FailRefused, services.FailListener, services.FailGrant, services.FailNotFound, services.FailAnswer:
			return true
		}
		return false
	}
	return errors.Is(err, services.ErrInvalid) || errors.Is(err, services.ErrNotFound)
}

// backoff waits longer the longer a report has waited: a minute at first, at most six hours.
func backoff(waited time.Duration) time.Duration {
	return min(max(time.Minute, waited/4), 6*time.Hour)
}
