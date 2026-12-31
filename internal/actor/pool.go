package actor

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"kitandbard/internal/reqid"
	"kitandbard/internal/yoto"
)

// Connection is a single session. It must not reconnect behind the actor.
type Connection interface {
	Send(context.Context, yoto.Command) error
	Close()
}

// Delivery callbacks must return promptly. Overflow abandons the session so a
// partial transition is never silently lost while subsequent packets are merged.
type Delivery struct {
	Packet func(yoto.Topic, []byte, bool)
	Lost   func()
}

// PoolOptions keeps credentials, transport, time and randomness at the boundary.
// Publish must be bounded and nonblocking with respect to browser consumers.
type PoolOptions struct {
	PlaySent       func(PlaySend)
	Account        func(context.Context) (string, error)
	AccountVersion func() uint64
	Discover       func(context.Context) ([]Identity, error)
	Dial           func(context.Context, Identity, Delivery) (Connection, error)
	Publish        func(string, []Snapshot)
	Now            func() time.Time
	Wait           func(context.Context, time.Duration) error
	Jitter         func(time.Duration) time.Duration
	Logger         *slog.Logger
	CommandEpoch   string
	AllowControl   func(string) bool
	AllowStart     func(yoto.CardSelection) bool
	// Watching reports whether a browser holds the player stream, and a count
	// that grows with each new one. Nil means never watched.
	Watching func() (bool, uint64)
}

// Pool owns its workers until Run returns. Run is called exactly once by the
// application lifecycle; cancellation joins every player before returning.
type Pool struct {
	opts          PoolOptions
	mu            sync.Mutex
	states        map[string]Snapshot
	status        string
	handles       map[string]playerHandle
	workers       sync.WaitGroup
	dials         chan struct{}
	failed        chan struct{}
	version       uint64
	controls      map[string]*controlMailbox
	streamNews    map[string]chan serviceHeard
	controlSerial uint64
	// discoveryFailures counts discovery attempts failed in a row.
	discoveryFailures int
}

type playerHandle struct {
	identity Identity
	cancel   context.CancelFunc
	done     chan struct{}
}

// NewPool does not touch the account, network, or start workers.
func NewPool(opts PoolOptions) (*Pool, error) {
	if opts.Account == nil || opts.Discover == nil || opts.Dial == nil || opts.Publish == nil ||
		opts.Now == nil || opts.Wait == nil || opts.Jitter == nil || opts.Logger == nil {
		return nil, errors.New("player runtime dependencies are required")
	}
	return &Pool{opts: opts, states: make(map[string]Snapshot), handles: make(map[string]playerHandle),
		dials: make(chan struct{}, 20), failed: make(chan struct{}, 1), status: "unavailable", controls: make(map[string]*controlMailbox), streamNews: make(map[string]chan serviceHeard)}, nil
}

// Run checks local account health each second; discovery uses the five-minute
// account budget. A sign-in failure stops all sockets, including healthy ones.
func (p *Pool) Run(ctx context.Context) {
	root, cancel := context.WithCancel(ctx)
	work := discoveryWork{results: make(chan discoveryResult, 1)}
	defer func() { cancel(); p.stopPlayers(); work.workers.Wait() }()
	defer p.recoverWorker()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for root.Err() == nil {
		p.pollDiscovery(root, &work)
		select {
		case <-root.Done():
			return
		case <-p.failed:
			p.stopPlayers()
			p.setStatus("needs_sign_in")
			if work.pending != nil {
				work.pending()
			}
			work.next = time.Time{}
		case result := <-work.results:
			work.pending()
			work.pending = nil
			if result.version != p.accountVersion() {
				work.next = time.Time{}
			} else if p.checkAccount(root) && !result.canceled {
				if p.applyDiscovery(root, result) == 1 {
					// One miss is often a blip: look again soon rather than in five minutes.
					work.next = p.opts.Now().Add(discoveryRetry)
				}
			}
		case <-tick.C:
		}
	}
}

type discoveryWork struct {
	pending context.CancelFunc
	next    time.Time
	results chan discoveryResult
	workers sync.WaitGroup
}

func (p *Pool) pollDiscovery(ctx context.Context, work *discoveryWork) {
	if version := p.accountVersion(); version != p.version {
		p.stopPlayers()
		p.setStatus("unavailable")
		p.version = version
		work.next = time.Time{}
		if work.pending != nil {
			work.pending()
		}
	}
	if !p.checkAccount(ctx) {
		work.next = time.Time{}
		if work.pending != nil {
			work.pending()
		}
		return
	}
	if work.pending == nil && !p.opts.Now().Before(work.next) {
		work.pending = p.discover(ctx, work.results, &work.workers)
		work.next = p.opts.Now().Add(5 * time.Minute)
	}
}

func (p *Pool) accountVersion() uint64 {
	if p.opts.AccountVersion == nil {
		return 0
	}
	return p.opts.AccountVersion()
}

func (p *Pool) checkAccount(ctx context.Context) bool {
	status, err := p.opts.Account(ctx)
	if err != nil {
		status = "unavailable"
	}
	if status != "ok" && status != "refreshing" {
		p.stopPlayers()
		p.setStatus(status)
		return false
	}
	return true
}

// discoveryRetry is how soon discovery is tried again after a first miss.
const discoveryRetry = time.Minute

// applyDiscovery returns how many attempts in a row have now failed.
func (p *Pool) applyDiscovery(ctx context.Context, result discoveryResult) int {
	failed := false
	if errors.Is(result.err, yoto.ErrSignInRequired) {
		p.stopPlayers()
		p.setStatus("needs_sign_in")
	} else if result.err == nil && validIdentities(result.players) {
		p.reconcile(ctx, result.players)
		p.setStatus("ready")
	} else {
		failed = true
		if len(p.handles) == 0 {
			p.setStatus("unavailable")
		}
		p.opts.Logger.WarnContext(ctx, "player discovery unavailable", "error", result.err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if failed {
		p.discoveryFailures++
	} else {
		p.discoveryFailures = 0
	}
	return p.discoveryFailures
}

// DiscoveryFailing reports whether player discovery has failed twice in a row
// for a reason other than sign-in. It is a warning sign only; a missed
// discovery leaves already-connected players running. One miss is not a sign:
// a single slow or refused device-list read, with the live link still up, once
// put "Can't reach Yoto" on every page for minutes.
func (p *Pool) DiscoveryFailing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.discoveryFailures >= 2
}

type discoveryResult struct {
	players  []Identity
	err      error
	canceled bool
	version  uint64
}

func (p *Pool) discover(ctx context.Context, results chan<- discoveryResult, workers *sync.WaitGroup) context.CancelFunc {
	ctx = reqid.Job(ctx, "player-discovery")
	bounded, cancel := context.WithTimeout(ctx, 45*time.Second)
	version := p.version
	workers.Go(func() {
		result := discoveryResult{err: errors.New("player discovery failed"), version: version}
		defer func() {
			if recover() != nil {
				p.opts.Logger.ErrorContext(ctx, "player discovery panicked", "stack", string(debug.Stack()))
			}
			result.canceled = bounded.Err() != nil
			select {
			case results <- result:
			case <-ctx.Done():
			}
		}()
		result.players, result.err = p.opts.Discover(bounded)
	})
	return cancel
}

func validIdentities(players []Identity) bool {
	if len(players) > 100 {
		return false
	}
	seen := make(map[string]bool)
	for _, player := range players {
		if player.ID == "" || len(player.ID) > 128 || strings.ContainsAny(player.ID, "/+#\x00") ||
			len(player.Name) > 512 || len(player.Model) > 512 || seen[player.ID] {
			return false
		}
		seen[player.ID] = true
	}
	return true
}

func (p *Pool) reconcile(ctx context.Context, players []Identity) {
	wanted := make(map[string]Identity)
	for _, identity := range players {
		wanted[identity.ID] = identity
	}
	for id, handle := range p.handles {
		if identity, ok := wanted[id]; !ok || identity != handle.identity {
			handle.cancel()
			<-handle.done
			delete(p.handles, id)
			p.mu.Lock()
			delete(p.states, id)
			p.mu.Unlock()
		}
	}
	var stagger time.Duration
	for _, identity := range players {
		if _, exists := p.handles[identity.ID]; exists {
			continue
		}
		stagger += 50*time.Millisecond + p.opts.Jitter(200*time.Millisecond)
		p.startPlayer(ctx, identity, stagger)
	}
}

func (p *Pool) startPlayer(ctx context.Context, identity Identity, delay time.Duration) {
	child, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	p.handles[identity.ID] = playerHandle{identity, cancel, done}
	p.update(Project(New(identity), p.opts.Now()))
	p.workers.Go(func() {
		defer close(done)
		defer p.recoverPlayer(identity)
		p.runPlayer(child, identity, delay)
	})
}

func (p *Pool) recoverPlayer(identity Identity) {
	if recover() == nil {
		return
	}
	p.opts.Logger.Error("player session panicked", "stack", string(debug.Stack()))
	p.mu.Lock()
	defer p.mu.Unlock()
	snapshot := p.states[identity.ID]
	snapshot.MQTTSession = "disconnected"
	snapshot.Connection, snapshot.Playback, snapshot.CardPresence = "offline", "unknown", "unknown"
	snapshot.CardID, snapshot.TrackTitle, snapshot.ChapterTitle = "", "", ""
	snapshot.SlotCardID, snapshot.ChapterKey = "", ""
	snapshot.TrackKey = ""
	snapshot.Position, snapshot.Duration = nil, nil
	snapshot.ControlRevision, snapshot.PlaybackControllable, snapshot.CanRefresh, snapshot.VolumeStep = "", false, false, nil
	snapshot.LightControllable = false
	snapshot.CardStartControllable = false
	snapshot.SleepTimerActive, snapshot.SleepTimerSeconds, snapshot.SleepTimerObservedAt = nil, nil, 0
	p.states[identity.ID] = snapshot
	p.publishLocked()
}

func (p *Pool) recoverWorker() {
	if recover() != nil {
		p.opts.Logger.Error("player runtime panicked", "stack", string(debug.Stack()))
	}
}

func (p *Pool) stopPlayers() {
	for _, handle := range p.handles {
		handle.cancel()
	}
	p.workers.Wait()
	clear(p.handles)
	p.mu.Lock()
	clear(p.states)
	p.mu.Unlock()
}

func (p *Pool) setStatus(status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status = status
	p.publishLocked()
}

func (p *Pool) update(snapshot Snapshot) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.states[snapshot.Player.ID] = snapshot
	p.publishLocked()
}

func (p *Pool) publishLocked() {
	players := make([]Snapshot, 0, len(p.states))
	if p.status == "ready" {
		for _, snapshot := range p.states {
			players = append(players, snapshot)
		}
		sort.Slice(players, func(i, j int) bool { return players[i].Player.ID < players[j].Player.ID })
	}
	p.opts.Publish(p.status, players)
}
