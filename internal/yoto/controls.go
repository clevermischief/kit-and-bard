package yoto

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"sync"
	"time"
)

// ErrCircuitOpen means the account is temporarily suspended after upstream failures.
var ErrCircuitOpen = errors.New("yoto: upstream circuit open")

// ErrRateLimited means the provider's cooldown exceeds this request's budget.
var ErrRateLimited = errors.New("yoto: upstream rate limited")

// Policy is an instance-local load budget, not a claim about Yoto's actual limits.
type Policy struct {
	AccountRate   float64
	AccountBurst  int
	InstanceRate  float64
	InstanceBurst int
	Attempts      int
	Budget        time.Duration
	CircuitAfter  int
	CircuitPause  time.Duration
}

// DefaultPolicy is deliberately conservative and overridable at composition time.
func DefaultPolicy() Policy {
	return Policy{AccountRate: 2, AccountBurst: 4, InstanceRate: 4, InstanceBurst: 8,
		Attempts: 4, Budget: 45 * time.Second, CircuitAfter: 5, CircuitPause: 30 * time.Second}
}

// ControlOptions injects time, cancellable waiting, and full jitter for offline tests.
type ControlOptions struct {
	Policy    Policy
	Now       func() time.Time
	Wait      func(context.Context, time.Duration) error
	Jitter    func(time.Duration) time.Duration
	Logger    *slog.Logger
	Transport http.RoundTripper // nil selects the configured production transport.
}

// Controls owns instance/account admission and bounded shared-read workers.
type Controls struct {
	opts      ControlOptions
	root      context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	instance  bucket
	accounts  map[string]*accountBudget
	flights   map[string]*readFlight
	closed    bool
	active    int
	idle      chan struct{}
	workers   sync.WaitGroup
	transport http.RoundTripper
}

// LogValue prevents the in-flight requests and credential-scoped keys reaching logs.
func (*Controls) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// NewControls starts no network work. Its caller owns Close after draining handlers.
func NewControls(ctx context.Context, opts ControlOptions) (*Controls, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p := opts.Policy
	if !validPolicy(p) {
		return nil, errors.New("invalid outbound policy")
	}
	if opts.Now == nil || opts.Wait == nil || opts.Jitter == nil || opts.Logger == nil {
		return nil, errors.New("outbound clock, wait, jitter and logger are required")
	}
	if opts.Transport == nil {
		opts.Transport = newManagedTransport()
	}
	root, cancel := context.WithCancel(ctx)
	idle := make(chan struct{})
	close(idle)
	return &Controls{opts: opts, root: root, cancel: cancel, idle: idle,
		instance: bucket{tokens: float64(p.InstanceBurst), last: opts.Now()},
		accounts: make(map[string]*accountBudget), flights: make(map[string]*readFlight), transport: opts.Transport}, nil
}

func validPolicy(p Policy) bool {
	if !validRate(p.AccountRate) || !validRate(p.InstanceRate) {
		return false
	}
	if p.AccountBurst < 1 || p.AccountBurst > 1024 || p.InstanceBurst < 1 || p.InstanceBurst > 1024 {
		return false
	}
	if p.Attempts < 1 || p.Attempts > 8 || p.Budget <= 0 || p.Budget > 2*time.Minute {
		return false
	}
	return p.CircuitAfter >= 1 && p.CircuitAfter <= 100 && p.CircuitPause > 0 && p.CircuitPause <= time.Hour
}

func validRate(rate float64) bool {
	return rate > 0 && rate <= 10000 && !math.IsNaN(rate) && !math.IsInf(rate, 0)
}

// Client binds a stable account ID, never an access token, to shared admission.
// This client never retries or coalesces by itself, so it is also safe for OAuth.
func (c *Controls) Client(accountID string) (*http.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.root.Err() != nil {
		return nil, errors.New("outbound controls closed")
	}
	if accountID == "" || len(accountID) > 128 {
		return nil, errors.New("stable account ID is required")
	}
	if c.accounts[accountID] == nil {
		if len(c.accounts) >= 64 {
			return nil, errors.New("outbound account budget capacity reached")
		}
		c.accounts[accountID] = &accountBudget{bucket: bucket{tokens: float64(c.opts.Policy.AccountBurst), last: c.opts.Now()}}
	}
	return &http.Client{Timeout: 15 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &accountTransport{owner: c, account: accountID}}, nil
}

// API constructs a managed REST client. Known reads can retry and share results;
// mutations, token requests and unknown endpoints cannot.
func (c *Controls) API(accountID, base string) (API, error) {
	client, err := c.Client(accountID)
	if err != nil {
		return API{}, err
	}
	return API{HTTP: client, Base: base, controls: c, accountID: accountID}, nil
}

func (c *Controls) beginLocked() {
	if c.active == 0 {
		c.idle = make(chan struct{})
	}
	c.active++
	c.workers.Add(1)
}

func (c *Controls) finishLocked() {
	c.active--
	c.workers.Done()
	if c.active == 0 {
		close(c.idle)
	}
}

// Close cancels queued/in-flight work and joins owned workers within ctx's limit.
func (c *Controls) Close(ctx context.Context) error {
	c.mu.Lock()
	c.closed = true
	c.cancel()
	idle := c.idle
	c.mu.Unlock()
	select {
	case <-idle:
		c.workers.Wait()
		if closer, ok := c.transport.(interface{ CloseIdleConnections() }); ok {
			closer.CloseIdleConnections()
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
