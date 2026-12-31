package hardware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"kitandbard/internal/yoto"
)

type Options struct {
	Read           func(context.Context, string) (yoto.DeviceConfig, error)
	Write          func(context.Context, string, yoto.DeviceConfig, uint64, func() bool) error
	Snapshot       func(context.Context, string, time.Time, yoto.DeviceConfig) error
	ReadUndo       func(context.Context, string) (UndoRecord, error)
	SaveUndo       func(context.Context, string, UndoRecord) error
	Allowed        func(string) bool
	AccountVersion func() uint64
	Now            func() time.Time
	Epoch          string
	// Observed, when set, hears every config this service reads or writes (the day and night
	// cache for the player tiles). It runs under the player's lock and must not block.
	Observed func(id string, view HardwareView)
}

type playerState struct {
	copy                *copyPlan
	undo                *undoPlan
	gate                chan struct{}
	revision, hash      string
	account, generation uint64
}

// Service has no background poller or mutation retry. One cancelable lock owns
// every app config read/snapshot/write/verification sequence for each player.
type Service struct {
	opts    Options
	mu      sync.Mutex
	players map[string]*playerState
}

func New(opts Options) (*Service, error) {
	if (opts.ReadUndo == nil) != (opts.SaveUndo == nil) {
		return nil, errors.New("hardware undo persistence must be paired")
	}
	if opts.Read == nil || opts.Write == nil || opts.Snapshot == nil || opts.Allowed == nil || opts.AccountVersion == nil || opts.Now == nil || opts.Epoch == "" {
		return nil, errors.New("hardware dependencies required")
	}
	return &Service{opts: opts, players: make(map[string]*playerState)}, nil
}

func (s *Service) acquire(ctx context.Context, id string) (*playerState, error) {
	if !s.opts.Allowed(id) {
		return nil, ErrUnavailable
	}
	s.mu.Lock()
	p := s.players[id]
	if p == nil && len(s.players) < 100 {
		p = &playerState{gate: make(chan struct{}, 1)}
		s.players[id] = p
	}
	s.mu.Unlock()
	if p == nil {
		return nil, ErrUnavailable
	}
	select {
	case p.gate <- struct{}{}:
		return p, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) valid(id string, account uint64) bool {
	return s.opts.Allowed(id) && account == s.opts.AccountVersion()
}

func (s *Service) Load(ctx context.Context, id string) (HardwareView, error) {
	p, err := s.acquire(ctx, id)
	if err != nil {
		return HardwareView{}, err
	}
	defer func() { <-p.gate }()
	account := s.opts.AccountVersion()
	cfg, err := s.opts.Read(ctx, id)
	if err != nil {
		return HardwareView{}, err
	}
	if !validConfig(cfg) || !s.valid(id, account) || ctx.Err() != nil {
		return HardwareView{}, ErrUnavailable
	}
	return s.decorateUndo(ctx, id, cfg, s.issue(id, p, cfg, account)), nil
}

// Peek reads a player's settings for display only. Unlike Load it issues no revision, so an
// editor already open on the player keeps its own.
func (s *Service) Peek(ctx context.Context, id string) (HardwareView, error) {
	p, err := s.acquire(ctx, id)
	if err != nil {
		return HardwareView{}, err
	}
	defer func() { <-p.gate }()
	account := s.opts.AccountVersion()
	cfg, err := s.opts.Read(ctx, id)
	if err != nil {
		return HardwareView{}, err
	}
	if !validConfig(cfg) || !s.valid(id, account) || ctx.Err() != nil {
		return HardwareView{}, ErrUnavailable
	}
	v := project(cfg)
	v.PlayerID, v.ReadAt = id, s.opts.Now().UnixMilli()
	s.observed(id, v)
	return v, nil
}

func (s *Service) observed(id string, v HardwareView) {
	if s.opts.Observed != nil {
		s.opts.Observed(id, v)
	}
}

func (s *Service) issue(id string, p *playerState, cfg yoto.DeviceConfig, account uint64) HardwareView {
	p.copy, p.undo = nil, nil
	p.generation++
	p.hash, p.account = fingerprint(cfg), account
	sum := sha256.Sum256([]byte(s.opts.Epoch + ":" + id + ":" + strconv.FormatUint(account, 10) + ":" + strconv.FormatUint(p.generation, 10) + ":" + p.hash))
	p.revision = hex.EncodeToString(sum[:])
	v := project(cfg)
	v.PlayerID, v.Revision, v.ReadAt = id, p.revision, s.opts.Now().UnixMilli()
	s.observed(id, v)
	return v
}

func (s *Service) Change(ctx context.Context, id string, input HardwareChange) (HardwareView, error) {
	p, err := s.acquire(ctx, id)
	if err != nil {
		return HardwareView{}, err
	}
	defer func() { <-p.gate }()
	if input.Revision == "" || input.Revision != p.revision || !s.valid(id, p.account) {
		return HardwareView{}, ErrConflict
	}
	cfg, err := s.opts.Read(ctx, id)
	if err != nil {
		return HardwareView{}, err
	}
	if !validConfig(cfg) || !s.valid(id, p.account) || fingerprint(cfg) != p.hash {
		return HardwareView{}, ErrConflict
	}
	want, err := prepare(cfg, input)
	if err != nil {
		return HardwareView{}, err
	}
	return s.commit(ctx, id, p, mutation{before: cfg, want: want, remember: true})
}

func fingerprint(cfg yoto.DeviceConfig) string {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
