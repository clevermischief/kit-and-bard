package cards

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/reqid"
	"kitandbard/internal/yoto"
)

type Repository interface {
	LoadCardTitles(context.Context) ([]Title, error)
	SaveCardTitle(context.Context, Title) error
}

type Options struct {
	Repository     Repository
	Fetch          func(context.Context, string) (yoto.CardTitleInfo, error)
	Publish        func(Fleet)
	AccountVersion func() uint64
	Now            func() time.Time
	Logger         *slog.Logger
}

type failure struct {
	version string
	until   time.Time
}

type lookup struct {
	id, version string
	account     uint64
	cancel      context.CancelFunc
}

// Resolver has one owned lookup worker (Run). Update performs no I/O and cannot
// wait for a provider, disk, or browser; lookups always republish the latest fleet.
type Resolver struct {
	opts     Options
	mu       sync.Mutex
	status   string
	players  []actor.Snapshot
	wanted   map[string]string
	cache    map[string]Title
	failures map[string]failure
	blocked  time.Time
	account  uint64
	active   *lookup
	wake     chan struct{}
}

func New(ctx context.Context, opts Options) (*Resolver, error) {
	if opts.Repository == nil || opts.Fetch == nil || opts.Publish == nil || opts.AccountVersion == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("card title dependencies are required")
	}
	rows, err := opts.Repository.LoadCardTitles(ctx)
	if err != nil {
		return nil, err
	}
	r := &Resolver{opts: opts, status: "unavailable", wanted: make(map[string]string), cache: make(map[string]Title),
		failures: make(map[string]failure), account: opts.AccountVersion(), wake: make(chan struct{}, 1)}
	for _, row := range rows {
		if validTitle(row) && len(r.cache) < CacheLimit {
			r.cache[row.ID] = row
		}
	}
	return r, nil
}

func (r *Resolver) Update(status string, snapshots []actor.Snapshot, replace bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	version := r.opts.AccountVersion()
	if version != r.account {
		r.account = version
		clear(r.failures)
		r.blocked = time.Time{}
	}
	r.status, r.players = status, []actor.Snapshot{}
	r.wanted = make(map[string]string)
	if status == "ready" {
		r.players = cloneSnapshots(snapshots)
		r.wanted = references(snapshots)
	}
	if r.active != nil {
		hint, exists := r.wanted[r.active.id]
		if !exists || hint != r.active.version || r.account != r.active.account {
			r.active.cancel()
		}
	}
	r.publishLocked(replace)
	r.notify()
}

// Run is called once and joined by the application before outbound controls or
// SQLite close. The single worker bounds concurrency without detached goroutines.
func (r *Resolver) Run(ctx context.Context) {
	defer func() {
		if recover() != nil {
			r.opts.Logger.ErrorContext(ctx, "card title worker panicked", "stack", string(debug.Stack()))
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.active != nil {
			r.active.cancel()
			r.active = nil
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
		case <-tick.C:
		}
		if task, work := r.next(reqid.Job(ctx, "card-titles")); task != nil {
			r.resolve(work, task)
			task.cancel()
			r.notify()
		}
	}
}

func (r *Resolver) next(ctx context.Context) (*lookup, context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.opts.Now()
	if ctx.Err() != nil || r.status != "ready" || now.Before(r.blocked) {
		return nil, nil
	}
	for _, id := range sortedIDs(r.wanted) {
		version := r.wanted[id]
		cached, found := r.cache[id]
		if found && (cached.Presentation != nil || !r.needsPresentation(id)) && (version == "" || version == cached.Version) {
			continue
		}
		if failed, exists := r.failures[id]; exists && failed.version == version && now.Before(failed.until) {
			continue
		}
		work, cancel := context.WithTimeout(ctx, 45*time.Second)
		task := &lookup{id: id, version: version, account: r.account, cancel: cancel}
		r.active = task
		return task, work
	}
	return nil, nil
}

func (r *Resolver) resolve(ctx context.Context, task *lookup) {
	row, err := r.fetch(ctx, task)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.active = nil
	hint, wanted := r.wanted[task.id]
	if !wanted || hint != task.version || r.account != task.account || r.account != r.opts.AccountVersion() {
		return
	}
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			r.recordFailure(task, ctx.Err())
		}
		return
	}
	if err != nil {
		r.recordFailure(task, err)
		return
	}
	delete(r.failures, task.id)
	r.cache[task.id] = row
	r.trimLocked()
	r.publishLocked(false)
}

func (r *Resolver) fetch(ctx context.Context, task *lookup) (Title, error) {
	metadata, err := r.opts.Fetch(ctx, task.id)
	if err == nil && (!yoto.ValidCardTitle(metadata.Title) || !yoto.ValidCardVersion(metadata.UpdatedAt)) {
		err = errors.New("invalid card metadata")
	}
	// Yoto serves only its current copy of a card, and a player can keep an older
	// one. That answer is filed under the version the player reported, so the
	// cover shows and the lookup is not repeated until the player's copy changes.
	version := task.version
	if version == "" {
		version = metadata.UpdatedAt
	}
	row := Title{ID: task.id, Name: metadata.Title, Version: version, FetchedAt: r.opts.Now().Unix()}
	row.Presentation = metadata.Presentation
	if row.Presentation == nil {
		row.Presentation = &yoto.CardPresentation{}
	}
	if err == nil && ctx.Err() == nil {
		if saveErr := r.opts.Repository.SaveCardTitle(ctx, row); saveErr != nil && ctx.Err() == nil {
			r.opts.Logger.WarnContext(ctx, "card title cache write unavailable")
		}
	}
	return row, err
}

func (r *Resolver) recordFailure(task *lookup, err error) {
	if len(r.failures) >= CacheLimit {
		clear(r.failures)
	}
	r.failures[task.id] = failure{task.version, r.opts.Now().Add(RetryAfter)}
	if errors.Is(err, yoto.ErrSignInRequired) || errors.Is(err, yoto.ErrScopeMissing) || errors.Is(err, yoto.ErrRateLimited) {
		r.blocked = r.opts.Now().Add(RetryAfter)
	}
}

func (r *Resolver) publishLocked(replace bool) {
	titles := make(map[string]string)
	presentation := make(map[string]*yoto.CardPresentation)
	for id := range r.wanted {
		if title, exists := r.cache[id]; exists {
			titles[id] = title.Name
			if r.wanted[id] == "" || r.wanted[id] == title.Version {
				presentation[id] = title.Presentation
			}
		}
	}
	r.opts.Publish(Fleet{Status: r.status, Players: cloneSnapshots(r.players), Titles: titles, Presentation: presentation, Replace: replace})
}

func (r *Resolver) needsPresentation(id string) bool {
	for _, player := range r.players {
		if player.Connection == "online" && (player.CardID == id || player.SlotCardID == id || player.LastCardID == id) {
			return true
		}
	}
	return false
}

func (r *Resolver) trimLocked() {
	for len(r.cache) > CacheLimit {
		oldest := ""
		for id, row := range r.cache {
			if _, wanted := r.wanted[id]; !wanted && (oldest == "" || row.FetchedAt < r.cache[oldest].FetchedAt) {
				oldest = id
			}
		}
		if oldest == "" {
			return
		}
		delete(r.cache, oldest)
	}
}

func (r *Resolver) notify() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func cloneSnapshots(snapshots []actor.Snapshot) []actor.Snapshot {
	result := append([]actor.Snapshot{}, snapshots...)
	for i := range result {
		row := &result[i]
		row.Battery, row.Volume = clone(row.Battery), clone(row.Volume)
		row.Charging = clone(row.Charging)
		row.Position, row.Duration = clone(row.Position), clone(row.Duration)
		row.VolumeStep = clone(row.VolumeStep)
		row.VolumeMax, row.DayMode = clone(row.VolumeMax), clone(row.DayMode)
		row.SleepTimerActive, row.SleepTimerSeconds = clone(row.SleepTimerActive), clone(row.SleepTimerSeconds)
	}
	return result
}

func clone[T any](value *T) *T {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}
