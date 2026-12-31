// Package routinerun runs routines. One owned loop feeds the pure routine core with
// published player views, timers and command results, saves every change and sends
// commands through the guarded actor with the player's current revision.
package routinerun

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/reqid"
	"kitandbard/internal/routines"
	"kitandbard/internal/yoto"
)

// Store is the routine storage the runner needs.
type Store interface {
	RunStore
	Routines(ctx context.Context) ([]routines.Routine, error)
	LastRoutineChapter(ctx context.Context, player, card string) (string, error)
}

// RunStore saves runs.
type RunStore interface {
	StartRoutineRun(ctx context.Context, ended []routines.Record, run routines.Run, now time.Time) (int64, error)
	SaveRoutineRun(ctx context.Context, record routines.Record, now time.Time) error
	ActiveRoutineRuns(ctx context.Context) ([]routines.Record, error)
	PruneRoutineRuns(ctx context.Context, cutoff time.Time) error
}

// Library prepares card details, so the actor accepts a card start.
type Library interface {
	Detail(ctx context.Context, id string) (yoto.CardDetail, error)
}

// Commands sends one guarded player command.
type Commands func(ctx context.Context, playerID string, request actor.ControlRequest) error

// RoutineEvent is published when a run starts, moves to another step or ends.
type RoutineEvent struct {
	RunID     int64           `json:"run_id"`
	RoutineID int64           `json:"routine_id"`
	PlayerID  string          `json:"player_id"`
	Status    routines.Status `json:"status"`
	Step      int             `json:"step"`
	Detail    string          `json:"detail,omitempty"`
}

type Options struct {
	Store    Store
	Library  Library
	Commands Commands
	Now      func() time.Time
	Location func() *time.Location // the household timezone, read on each use
	Logger   *slog.Logger
	Publish  func(RoutineEvent) // optional
	// Streams checks a stream card as a routine starts it and tells the household when it
	// does not answer. Optional; it never holds up or blocks the play step.
	Streams *StreamCheck
	// Stream says whether the track a player is on is a stream and where a connected service
	// says its sound is, so a routine sees the ends of chapters inside it. Optional;
	// it must not block. Poke is called when its answer has changed.
	Stream func(player, card, chapter, track string) (bool, routines.StreamPart)
}

var (
	ErrNotRunning  = errors.New("routines are not running")
	ErrNotAssigned = errors.New("routine is not assigned to this player")
)

const (
	retention      = 90 * 24 * time.Hour
	pruneEvery     = 24 * time.Hour
	commandTimeout = 10 * time.Second
	maxSleep       = time.Minute
)

type Runner struct {
	opts     Options
	poke     chan struct{}
	changed  chan struct{}
	requests chan request
	results  chan result
	done     chan struct{}
	running  atomic.Bool
	work     sync.WaitGroup

	mu     sync.Mutex
	latest map[string]actor.Snapshot

	// Owned by the loop.
	routines []routines.Routine
	runs     map[string]*routines.Record // the active run of each player
	handled  map[string]time.Time        // start times decided by this process
	pruned   time.Time
}

type result struct {
	runID  int64
	result routines.Result
}

func New(opts Options) (*Runner, error) {
	if opts.Store == nil || opts.Library == nil || opts.Commands == nil || opts.Now == nil || opts.Location == nil || opts.Logger == nil {
		return nil, errors.New("routine runner is missing a dependency")
	}
	return &Runner{opts: opts, poke: make(chan struct{}, 1), changed: make(chan struct{}, 1), requests: make(chan request),
		results: make(chan result), done: make(chan struct{}), latest: map[string]actor.Snapshot{},
		runs: map[string]*routines.Record{}, handled: map[string]time.Time{}}, nil
}

// Observe takes the published player views. It never blocks: the loop reads the latest.
func (r *Runner) Observe(snapshots []actor.Snapshot) {
	r.mu.Lock()
	for _, snapshot := range snapshots {
		r.latest[snapshot.Player.ID] = snapshot
	}
	r.mu.Unlock()
	signal(r.poke)
}

// Poke looks at the running routines again without a new player report.
func (r *Runner) Poke() { signal(r.poke) }

// Changed reloads the routines after one was saved or deleted.
func (r *Runner) Changed() { signal(r.changed) }

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Run owns the loop until ctx ends. Commands still in flight are waited for.
func (r *Runner) Run(ctx context.Context) error {
	if !r.running.CompareAndSwap(false, true) {
		return errors.New("routine runner already ran")
	}
	defer close(r.done)
	defer r.running.Store(false)
	defer r.work.Wait()
	if err := r.start(reqid.Job(ctx, "routines")); err != nil {
		r.opts.Logger.ErrorContext(ctx, "routines could not start", "error", err)
		return err
	}
	timer := time.NewTimer(r.untilNext())
	defer timer.Stop()
	for {
		ctx := reqid.Job(ctx, "routines") // One id per event handled.
		select {
		case <-ctx.Done():
			return nil
		case <-r.poke:
			r.observe(ctx)
		case <-r.changed:
			if r.reload(ctx) == nil {
				r.schedule(ctx)
			}
		case res := <-r.results:
			r.result(ctx, res)
		case req := <-r.requests:
			req.reply <- r.handle(ctx, req)
		case <-timer.C:
			r.tick(ctx)
		}
		timer.Reset(r.untilNext())
	}
}

// start loads the routines and resumes the runs saved before a restart.
func (r *Runner) start(ctx context.Context) error {
	if err := r.reload(ctx); err != nil {
		return err
	}
	records, err := r.opts.Store.ActiveRoutineRuns(ctx)
	if err != nil {
		return err
	}
	now := r.opts.Now()
	for i := range records {
		record := &records[i]
		before := record.Run
		run, out := routines.Resume(record.Run, record.SavedAt, now)
		if run.Status.Active() {
			r.runs[run.PlayerID] = record
		}
		r.commit(ctx, record, before, run, out)
	}
	r.tick(ctx)
	return nil
}

func (r *Runner) reload(ctx context.Context) error {
	all, err := r.opts.Store.Routines(ctx)
	if err != nil {
		r.opts.Logger.WarnContext(ctx, "routines could not be loaded", "error", err)
		return err
	}
	r.routines = all
	return nil
}

func (r *Runner) routine(id int64) (routines.Routine, bool) {
	for _, rt := range r.routines {
		if rt.ID == id {
			return rt, true
		}
	}
	return routines.Routine{}, false
}

// untilNext is how long the loop may sleep: to the next run deadline or the next minute,
// when start times are checked.
func (r *Runner) untilNext() time.Duration {
	now := r.opts.Now()
	next := now.Truncate(time.Minute).Add(time.Minute)
	for _, record := range r.runs {
		if wake := routines.NextWake(record.Run); !wake.IsZero() && wake.Before(next) {
			next = wake
		}
	}
	wait := next.Sub(now)
	if wait < 0 {
		return 0
	}
	return min(wait, maxSleep)
}

func (r *Runner) tick(ctx context.Context) {
	now := r.opts.Now()
	r.schedule(ctx)
	for _, record := range r.active() {
		if wake := routines.NextWake(record.Run); !wake.IsZero() && !now.Before(wake) {
			r.advance(ctx, record, routines.Input{Kind: routines.InputTick})
		}
	}
	if now.Sub(r.pruned) >= pruneEvery {
		if err := r.opts.Store.PruneRoutineRuns(ctx, now.Add(-retention)); err != nil {
			r.opts.Logger.WarnContext(ctx, "routine run log could not be pruned", "error", err)
		} else {
			r.pruned = now
		}
	}
}

func (r *Runner) observe(ctx context.Context) {
	for _, record := range r.active() {
		r.advance(ctx, record, routines.Input{Kind: routines.InputObserve})
	}
}

// active copies the active runs, so advancing one may end it while the caller ranges.
func (r *Runner) active() []*routines.Record {
	out := make([]*routines.Record, 0, len(r.runs))
	for _, record := range r.runs {
		out = append(out, record)
	}
	return out
}

func (r *Runner) result(ctx context.Context, res result) {
	for _, record := range r.runs {
		if record.ID == res.runID {
			r.advance(ctx, record, routines.Input{Kind: routines.InputResult, Result: res.result})
			return
		}
	}
}
