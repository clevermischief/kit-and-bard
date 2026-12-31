package players

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"kitandbard/internal/actor"
)

// Repository serializes writes and keeps snapshot updates separate from prefs.
type Repository interface {
	LoadPlayers(context.Context) (Collection, error)
	SavePlayerSnapshots(context.Context, []Record) error
	PutPlayerPreferences(context.Context, Change) (Collection, error)
}

type Options struct {
	Repository       Repository
	Publish          func(string, []actor.Snapshot, bool)
	Logger           *slog.Logger
	RecordingChanged func([]Record)
}

// Service's Update path has no I/O. Run owns coalesced background persistence;
// preference requests wait for a durable commit before broadcasting changes.
type Service struct {
	opts       Options
	mu         sync.Mutex
	records    map[string]Record
	live       map[string]actor.Snapshot
	status     string
	generation uint64
	saved      uint64
	operations chan struct{}
}

// New loads historical evidence but never publishes it as a discovered fleet.
// Only current-account discovery may introduce an ID into a live snapshot.
func New(ctx context.Context, opts Options) (*Service, error) {
	if opts.Repository == nil || opts.Publish == nil || opts.Logger == nil {
		return nil, errors.New("player persistence dependencies are required")
	}
	collection, err := opts.Repository.LoadPlayers(ctx)
	if err != nil {
		return nil, err
	}
	s := &Service{opts: opts, records: make(map[string]Record), live: make(map[string]actor.Snapshot),
		status: "unavailable", operations: make(chan struct{}, 1)}
	for _, record := range collection.Players {
		s.records[record.ID] = cloneRecord(record)
	}
	if opts.RecordingChanged != nil {
		opts.RecordingChanged(collection.Players)
	}
	return s, nil
}

// Update accepts a complete, trusted actor fleet. Hidden players are collected
// and persisted normally, but filtered before REST/SSE publication.
func (s *Service) Update(status string, snapshots []actor.Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
	clear(s.live)
	if status == "ready" {
		s.updateRecords(snapshots)
	}
	s.publishLocked(false)
}

func (s *Service) updateRecords(snapshots []actor.Snapshot) {
	wanted := make(map[string]bool)
	var nextOrder int64
	for _, record := range s.records {
		nextOrder = max(nextOrder, record.SortOrder+1)
	}
	for _, snapshot := range snapshots {
		id := snapshot.Player.ID
		wanted[id] = true
		previous, found := s.records[id]
		if !found {
			previous.SortOrder = nextOrder
			nextOrder++
		}
		updated := mergeRecord(previous, snapshot)
		if !sameRecord(previous, updated) {
			s.generation++
		}
		s.records[id] = updated
		s.live[id] = cloneSnapshot(snapshot)
	}
	for id, record := range s.records {
		if record.Active && !wanted[id] {
			record.Active = false
			s.records[id] = record
			s.generation++
		}
	}
}

func (s *Service) publishLocked(replace bool) {
	visible := make([]actor.Snapshot, 0, len(s.live))
	if s.status == "ready" {
		for _, record := range Ordered(s.activeRecordsLocked()) {
			if snapshot, exists := s.live[record.ID]; exists && !record.Hidden {
				visible = append(visible, display(snapshot, record))
			}
		}
	}
	s.opts.Publish(s.status, visible, replace)
}

func (s *Service) activeRecordsLocked() []Record {
	records := make([]Record, 0, len(s.records))
	for _, record := range s.records {
		if record.Active {
			records = append(records, cloneRecord(record))
		}
	}
	return records
}

// Preferences returns a consistent collection for the metadata-only HTTP adapter.
func (s *Service) Preferences(ctx context.Context) (Collection, error) {
	if err := s.acquire(ctx); err != nil {
		return Collection{}, err
	}
	defer s.release()
	if err := s.requireDiscovery(); err != nil {
		return Collection{}, err
	}
	if err := s.flush(ctx); err != nil {
		return Collection{}, err
	}
	collection, err := s.opts.Repository.LoadPlayers(ctx)
	if err == nil {
		s.applyPreferences(collection)
	}
	return collection, err
}

func (s *Service) SavePreferences(ctx context.Context, change Change) (Collection, error) {
	if err := s.acquire(ctx); err != nil {
		return Collection{}, err
	}
	defer s.release()
	if err := s.requireDiscovery(); err != nil {
		return Collection{}, err
	}
	if err := s.flush(ctx); err != nil {
		return Collection{}, err
	}
	collection, err := s.opts.Repository.PutPlayerPreferences(ctx, change)
	if err == nil {
		s.applyPreferences(collection)
	}
	return collection, err
}

func (s *Service) requireDiscovery() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status != "ready" {
		return ErrNotReady
	}
	return nil
}

// DisplayName is the household's name for a player: its alias, else its own name.
func (s *Service) DisplayName(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.records[id]
	if record.Alias != "" {
		return record.Alias
	}
	return record.Name
}

// ControlAllowed is a local, fail-closed visibility check at dispatch time.
func (s *Service) ControlAllowed(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, exists := s.records[id]
	_, live := s.live[id]
	return s.status == "ready" && exists && live && record.Active && !record.Hidden
}

// SettingsAllowed is ControlAllowed for a player's own settings: a player the household hid
// from the Players page keeps its volume limits and alarms editable on its page. Live
// controls, shortcuts and card starts still use ControlAllowed.
func (s *Service) SettingsAllowed(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, exists := s.records[id]
	_, live := s.live[id]
	return s.status == "ready" && exists && live && record.Active
}

func (s *Service) applyPreferences(collection Collection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, stored := range collection.Players {
		if record, exists := s.records[stored.ID]; exists {
			changed = changed || record.Alias != stored.Alias || record.SortOrder != stored.SortOrder || record.Hidden != stored.Hidden || record.ShellColour != stored.ShellColour
			record.Alias, record.SortOrder, record.Hidden = stored.Alias, stored.SortOrder, stored.Hidden
			record.ShellColour = stored.ShellColour
			changed = changed || record.HistoryPaused != stored.HistoryPaused
			record.HistoryPaused, record.HistoryRevision = stored.HistoryPaused, stored.HistoryRevision
			s.records[stored.ID] = record
		}
	}
	if s.opts.RecordingChanged != nil {
		s.opts.RecordingChanged(collection.Players)
	}
	s.publishLocked(changed)
}

func (s *Service) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case s.operations <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) release() { <-s.operations }

// DeleteHistory serializes the revision change with preference edits. The SQL
// revision check also rejects snapshots already copied by a background flush.
func (s *Service) DeleteHistory(ctx context.Context, id string, remove func(context.Context, string) (int64, error)) (int64, error) {
	if err := s.acquire(ctx); err != nil {
		return 0, err
	}
	defer s.release()
	if err := s.flush(ctx); err != nil {
		return 0, err
	}
	n, err := remove(ctx, id)
	// A canceled request or a failed vacuum can follow a successful commit.
	refresh, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	current, loadErr := s.opts.Repository.LoadPlayers(refresh)
	if loadErr == nil {
		s.applyPreferences(current)
	}
	return n, errors.Join(err, loadErr)
}
