package diagnostics

import (
	"context"
	"encoding/json"
	"errors"
	"kitandbard/internal/reqid"
	"log/slog"
	"net/netip"
	"runtime/debug"
	"sync"
	"time"
)

type Repository interface {
	Setting(context.Context, string) (json.RawMessage, bool, error)
	PutSetting(context.Context, string, json.RawMessage) error
}

type Options struct {
	Repository Repository
	Targets    []Target
	Probe      func(context.Context, Target) string
	Now        func() time.Time
	Jitter     func(time.Duration) time.Duration
	Logger     *slog.Logger
	// Notice receives each released notice for external alerts. It is called with
	// the service lock held, so it must not block or call back into the service.
	Notice func(string)
	// Address, when set, runs after the host targets in every round: one HTTPS
	// request that proves web traffic works and returns the public address.
	// AddressHost labels its result row. Its outcome never decides a cause alone.
	Address     func(context.Context) (string, netip.Addr)
	AddressHost string
}

// FirstCheckAfter is how long after start the first automatic round runs, so a
// restart is not followed by a full interval with no evidence.
const FirstCheckAfter = time.Minute

// EarlyEvery is the floor between early rounds requested by warning signs. It
// keeps the rule that nothing is scheduled faster than every five minutes.
const EarlyEvery = 5 * time.Minute

// Service runs all checks serially on its caller-owned Run goroutine. Reads and
// manual requests cannot launch extra workers. No result survives a restart.
type Service struct {
	opts                Options
	mu                  sync.Mutex
	writes              sync.Mutex
	report              Report
	wake                chan struct{}
	failures, successes int
	incident            bool
	pending             string
	earlyAfter          time.Time
}

func New(ctx context.Context, opts Options) (*Service, error) {
	if opts.Repository == nil || opts.Now == nil || opts.Probe == nil || opts.Jitter == nil || opts.Logger == nil {
		return nil, errors.New("diagnostics dependencies required")
	}
	cfg := DefaultConfig()
	raw, found, err := opts.Repository.Setting(ctx, "diagnostics")
	if err != nil {
		return nil, err
	}
	if found {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, errors.New("invalid stored diagnostics configuration")
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	s := &Service{opts: opts, wake: make(chan struct{}, 1), report: Report{Config: cfg.normalized(), Results: []Result{}}}
	s.opts.Targets = append([]Target(nil), opts.Targets...)
	return s, nil
}

func (s *Service) Current() Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.report
	v.Config.Resolvers = append([]string(nil), v.Config.Resolvers...)
	v.Results = append([]Result{}, v.Results...)
	return v
}

// Request coalesces queued/running work and enforces a shared 60-second floor.
func (s *Service) Request(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report.Running {
		return true
	}
	if now.UnixMilli() < s.report.ManualAfter {
		return false
	}
	s.queueLocked(now)
	return true
}

func (s *Service) queueLocked(now time.Time) {
	s.report.Running = true
	s.report.ManualAfter = now.Add(time.Minute).UnixMilli()
	s.wake <- struct{}{}
}

// RequestEarly is the health monitor's request after a warning sign. It
// coalesces with running work, respects the manual cooldown, and runs at most
// once per EarlyEvery. Disabled automatic checks also disable early ones.
func (s *Service) RequestEarly(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report.Running {
		return true
	}
	if !s.report.Config.Enabled || now.Before(s.earlyAfter) || now.UnixMilli() < s.report.ManualAfter {
		return false
	}
	s.earlyAfter = now.Add(EarlyEvery)
	s.queueLocked(now)
	return true
}

// SetAway changes only the away-from-home wording. Unlike Configure it keeps the
// current results, because the checked targets are unchanged.
func (s *Service) SetAway(ctx context.Context, away string) error {
	if away != AwayHome && away != AwayVPN {
		return errors.New("invalid away setting")
	}
	s.writes.Lock()
	defer s.writes.Unlock()
	s.mu.Lock()
	cfg := s.report.Config
	s.mu.Unlock()
	cfg.Resolvers = append([]string(nil), cfg.Resolvers...)
	cfg.Away = away
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := s.opts.Repository.PutSetting(ctx, "diagnostics", raw); err != nil {
		return err
	}
	s.mu.Lock()
	s.report.Config.Away = away
	s.mu.Unlock()
	return nil
}

// Configure rejects changes during a check, preventing old results being
// presented as evidence for a newly configured target set.
func (s *Service) Configure(ctx context.Context, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	cfg = cfg.normalized()
	s.writes.Lock()
	defer s.writes.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report.Running {
		return errors.New("diagnostics busy")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := s.opts.Repository.PutSetting(ctx, "diagnostics", raw); err != nil {
		return err
	}
	cfg.Resolvers = append([]string(nil), cfg.Resolvers...)
	s.report.Config = cfg
	s.report.Results = []Result{}
	s.report.Notice, s.report.NoticeAt = "", 0
	s.failures, s.successes, s.incident = 0, 0, false
	s.pending = ""
	s.scheduleLocked(s.opts.Now())
	return nil
}

func (s *Service) Run(ctx context.Context) {
	defer func() {
		s.mu.Lock()
		s.report.Running = false
		s.mu.Unlock()
		if recover() != nil {
			s.opts.Logger.ErrorContext(ctx, "diagnostics worker stopped unexpectedly", "stack", string(debug.Stack()))
		}
	}()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	s.mu.Lock()
	if s.report.Config.Enabled && s.report.NextCheckAt == 0 {
		s.report.NextCheckAt = s.opts.Now().Add(FirstCheckAfter + s.opts.Jitter(30*time.Second)).UnixMilli()
	}
	s.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(s.opts.Now())
		case <-s.wake:
			s.check(reqid.Job(ctx, "diagnostics"))
		}
	}
}

func (s *Service) tick(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.report.Running && s.report.NextCheckAt > 0 && now.UnixMilli() >= s.report.NextCheckAt {
		s.queueLocked(now)
	}
}

func (s *Service) scheduleLocked(now time.Time) {
	s.report.NextCheckAt = 0
	if s.report.Config.Enabled {
		delay := time.Duration(s.report.Config.IntervalMinutes)*time.Minute + s.opts.Jitter(30*time.Second)
		s.report.NextCheckAt = now.Add(delay).UnixMilli()
	}
}

func (s *Service) check(ctx context.Context) {
	previous := s.Current()
	targets := append([]Target(nil), s.opts.Targets...)
	for _, host := range previous.Config.Resolvers {
		targets = append(targets, Target{Kind: "resolver", Host: host})
	}
	results := make([]Result, 0, len(targets))
	budget, stop := context.WithTimeout(ctx, 45*time.Second)
	defer stop()
	for _, target := range targets {
		started := s.opts.Now()
		limited, cancel := context.WithTimeout(budget, 5*time.Second)
		status := s.opts.Probe(limited, target)
		cancel()
		finished := s.opts.Now()
		row := Result{Kind: target.Kind, Host: target.Host, Status: status, CheckedAt: finished.UnixMilli(), LatencyMS: max(0, finished.Sub(started).Milliseconds())}
		for _, old := range previous.Results {
			if old.Host == row.Host && old.Kind == row.Kind {
				row.LastSuccessAt = old.LastSuccessAt
			}
		}
		if status == "reachable" {
			row.LastSuccessAt = row.CheckedAt
		}
		results = append(results, row)
		if ctx.Err() != nil {
			break
		}
	}
	address := netip.Addr{}
	if s.opts.Address != nil && ctx.Err() == nil {
		var row Result
		row, address = s.checkAddress(budget, previous)
		results = append(results, row)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.report.Running = false
	if ctx.Err() != nil {
		return
	}
	s.report.Results = results
	now := s.opts.Now()
	s.observeAddressLocked(address, now)
	s.observeLocked(results, now)
	s.scheduleLocked(now)
}
