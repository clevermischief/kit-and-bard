package battery

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/players"
	"kitandbard/internal/reqid"
)

type PolicySave struct {
	Change                BatteryConfigChange
	Cutoff, ContextCutoff int64
}

type Repository interface {
	BatteryConfig(context.Context) (BatteryConfig, error)
	PutBatteryConfig(context.Context, PolicySave) (BatteryConfig, error)
	SaveBattery(context.Context, Batch) error
}

type Options struct {
	Repository  Repository
	Now         func() time.Time
	HistoryDays func() int
	Epoch       string
	Logger      *slog.Logger
}

type recordingPolicy struct {
	paused          bool
	revision, after int64
}
type sampleKey struct {
	player, session string
	at              int64
}

type Service struct {
	opts              Options
	mu                sync.Mutex
	writer            sync.Mutex
	config            BatteryConfig
	after             int64
	states            map[string]observationState
	recording         map[string]recordingPolicy
	dirty             map[sampleKey]BatterySample
	nextPrune         time.Time
	prunedHistoryDays int
}

func New(ctx context.Context, opts Options) (*Service, error) {
	if opts.Repository == nil || opts.Now == nil || opts.HistoryDays == nil || opts.Logger == nil || opts.Epoch == "" {
		return nil, errors.New("invalid battery collector options")
	}
	config, err := opts.Repository.BatteryConfig(ctx)
	if err != nil {
		return nil, err
	}
	return &Service{opts: opts, config: config, states: make(map[string]observationState), recording: make(map[string]recordingPolicy), dirty: make(map[sampleKey]BatterySample)}, nil
}

// Update is a bounded, non-I/O publication consumer. It receives raw actor
// snapshots before hidden-player filtering or historical snapshot decoration.
func (s *Service) Update(status string, snapshots []actor.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.config.Enabled {
		return
	}
	seen := make(map[string]bool)
	if status == "ready" && len(s.dirty) < PendingLimit {
		for _, v := range snapshots {
			seen[v.Player.ID] = true
			s.update(v)
		}
	}
	for id, state := range s.states {
		if !seen[id] {
			state.broken = true
			s.states[id] = state
		}
	}
}

func (s *Service) update(v actor.Snapshot) {
	if len(s.dirty) >= PendingLimit {
		state := s.states[v.Player.ID]
		state.broken = true
		s.states[v.Player.ID] = state
		return
	}
	now := s.opts.Now().UnixMilli()
	previous := s.states[v.Player.ID]
	// Unknown evidence must break continuity even when there is no new valid
	// battery/charging clock with which to create a persisted sample.
	if v.Connection != "online" || v.Battery == nil && previous.saved.Battery != nil {
		previous.broken = true
		s.states[v.Player.ID] = previous
	}
	if v.BatteryObservedAt <= s.after {
		v.Battery, v.BatteryObservedAt = nil, 0
	}
	if v.ChargingObservedAt <= s.after {
		v.Charging, v.ChargingObservedAt = nil, 0
	}
	if v.VolumeObservedAt <= s.after {
		v.Volume, v.VolumeObservedAt = nil, 0
	}
	if max(v.BatteryObservedAt, v.ChargingObservedAt) <= s.after {
		return
	}
	next, sample := observe(previous, v, s.opts.Epoch, now)
	s.states[v.Player.ID] = next
	if sample == nil {
		return
	}
	policy := s.recording[v.Player.ID]
	if s.config.CardContext && !policy.paused && min(v.PlaybackObservedAt, v.CardObservedAt) > max(policy.after, s.after) {
		attachContext(sample, v, now)
	}
	sample.PolicyRevision, sample.RecordingRevision = s.config.Revision, policy.revision
	s.dirty[sampleKey{sample.PlayerID, sample.SessionID, sample.At}] = *sample
}

func (s *Service) SetRecording(records []players.Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, record := range records {
		previous, known := s.recording[record.ID]
		if known && previous.paused == record.HistoryPaused && previous.revision == record.HistoryRevision {
			continue
		}
		policy := recordingPolicy{paused: record.HistoryPaused, revision: record.HistoryRevision}
		if known || policy.paused {
			policy.after = s.opts.Now().UnixMilli()
		}
		s.recording[record.ID] = policy
		s.resetPending(record.ID, policy, known)
	}
}

func (s *Service) resetPending(player string, policy recordingPolicy, changed bool) {
	for key, sample := range s.dirty {
		if sample.PlayerID != player {
			continue
		}
		if changed || policy.paused {
			clearContext(&sample)
		}
		sample.RecordingRevision = policy.revision
		s.dirty[key] = sample
	}
}

func clearContext(sample *BatterySample) {
	sample.CardID, sample.Playback, sample.CardTitle = "", "", ""
	sample.CardAt, sample.PlaybackAt = 0, 0
}

func (s *Service) Config() BatteryConfig { s.mu.Lock(); defer s.mu.Unlock(); return s.config }

func (s *Service) Configure(ctx context.Context, change BatteryConfigChange) (BatteryConfig, error) {
	if err := change.Config.Validate(); err != nil {
		return BatteryConfig{}, err
	}
	// Card context is retired: the battery view takes the card from History.
	change.Config.CardContext = false
	s.writer.Lock()
	defer s.writer.Unlock()
	s.mu.Lock()
	previous := s.config
	s.mu.Unlock()
	if change.Config.Revision != previous.Revision {
		return previous, ErrConflict
	}
	if change.Config.RetentionDays < previous.RetentionDays && !change.ConfirmShortening {
		return previous, ErrConfirmation
	}
	now := s.opts.Now()
	config, err := s.opts.Repository.PutBatteryConfig(ctx, PolicySave{Change: change, Cutoff: now.Add(-time.Duration(change.Config.RetentionDays) * 24 * time.Hour).UnixMilli(), ContextCutoff: s.contextCutoff(now)})
	if err != nil {
		return previous, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config, s.after = config, now.UnixMilli()
	clear(s.dirty)
	// Preserve generations, but break continuity and require new receipts.
	for id, state := range s.states {
		state.broken = true
		s.states[id] = state
	}
	return config, nil
}

func (s *Service) contextCutoff(now time.Time) int64 {
	return now.Add(-time.Duration(s.opts.HistoryDays()) * 24 * time.Hour).UnixMilli()
}

func (s *Service) Flush(ctx context.Context) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	s.mu.Lock()
	config := s.config
	samples := make([]BatterySample, 0, len(s.dirty))
	for _, sample := range s.dirty {
		samples = append(samples, sample)
	}
	s.mu.Unlock()
	now := s.opts.Now()
	historyDays := s.opts.HistoryDays()
	prune := !now.Before(s.nextPrune) || historyDays != s.prunedHistoryDays
	if len(samples) == 0 && !prune {
		return nil
	}
	if err := s.opts.Repository.SaveBattery(ctx, Batch{Samples: samples, Cutoff: now.Add(-time.Duration(config.RetentionDays) * 24 * time.Hour).UnixMilli(), ContextCutoff: now.Add(-time.Duration(historyDays) * 24 * time.Hour).UnixMilli(), Prune: prune}); err != nil {
		return err
	}
	if prune {
		s.nextPrune = now.Add(24 * time.Hour)
		s.prunedHistoryDays = historyDays
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sample := range samples {
		delete(s.dirty, sampleKey{sample.PlayerID, sample.SessionID, sample.At})
	}
	return nil
}

// Run is owned and joined by main. A failed flush retains bounded observations.
func (s *Service) Run(ctx context.Context) {
	defer func() {
		if recover() != nil {
			s.opts.Logger.ErrorContext(ctx, "battery collector panicked", "stack", string(debug.Stack()))
		}
	}()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	failed := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			ctx := reqid.Job(ctx, "battery")
			err := s.Flush(ctx)
			if err != nil && !failed && ctx.Err() == nil {
				s.opts.Logger.ErrorContext(ctx, "battery observations could not be saved; retrying")
			}
			failed = err != nil
		}
	}
}
