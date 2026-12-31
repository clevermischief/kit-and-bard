package health

import (
	"context"
	"errors"
	"kitandbard/internal/reqid"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// StepEvery is how often the service looks at the evidence. Every look is a
// local read: in-memory state and the credential vault, never the network.
const StepEvery = 5 * time.Second

// Options keeps time and every source at the composition root.
type Options struct {
	Now      func() time.Time
	Evidence func(context.Context) Evidence
	// Request asks diagnostics for an early round; nil when Players is off.
	Request func(time.Time) bool
	// Publish receives each changed verdict. It must not block.
	Publish func(Verdict)
	Logger  *slog.Logger
}

// Service owns one Tracker on its caller-owned Run goroutine.
type Service struct {
	opts    Options
	mu      sync.Mutex
	tracker Tracker
	current Verdict
}

func New(opts Options) (*Service, error) {
	if opts.Now == nil || opts.Evidence == nil || opts.Logger == nil {
		return nil, errors.New("health dependencies required")
	}
	return &Service{opts: opts, current: Verdict{State: StateOK}}, nil
}

// Current is the latest verdict; it never triggers work.
func (s *Service) Current() Verdict {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

func (s *Service) Run(ctx context.Context) {
	defer func() {
		if recover() != nil {
			s.opts.Logger.ErrorContext(ctx, "health worker stopped unexpectedly", "stack", string(debug.Stack()))
		}
	}()
	ticker := time.NewTicker(StepEvery)
	defer ticker.Stop()
	for {
		s.step(reqid.Job(ctx, "health"))
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) step(ctx context.Context) {
	bounded, cancel := context.WithTimeout(ctx, 2*time.Second)
	evidence := s.opts.Evidence(bounded)
	cancel()
	if ctx.Err() != nil {
		return
	}
	now := s.opts.Now()
	s.mu.Lock()
	verdict, want := s.tracker.Step(now, evidence)
	changed := verdict != s.current
	s.current = verdict
	s.mu.Unlock()
	if want && s.opts.Request != nil {
		s.opts.Request(now)
	}
	if changed && s.opts.Publish != nil {
		s.opts.Publish(verdict)
	}
}
