package players

import (
	"context"
	"kitandbard/internal/reqid"
	"runtime/debug"
	"time"
)

// Run coalesces changes into at most one write every two seconds. Its caller
// owns the goroutine, stops actors first, joins this worker, then calls Flush
// within the application's remaining shutdown budget before closing SQLite.
func (s *Service) Run(ctx context.Context) {
	defer func() {
		if recover() != nil {
			s.opts.Logger.ErrorContext(ctx, "player persistence panicked", "stack", string(debug.Stack()))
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
			failed = s.savePeriodic(reqid.Job(ctx, "player-snapshots"), failed)
		}
	}
}

func (s *Service) savePeriodic(ctx context.Context, failed bool) bool {
	if err := s.Flush(ctx); err == nil {
		return false
	}
	if !failed && ctx.Err() == nil {
		s.opts.Logger.ErrorContext(ctx, "player snapshots could not be saved; retrying")
	}
	return true
}

func (s *Service) Flush(ctx context.Context) error {
	if err := s.acquire(ctx); err != nil {
		return err
	}
	defer s.release()
	return s.flush(ctx)
}

func (s *Service) flush(ctx context.Context) error {
	s.mu.Lock()
	generation := s.generation
	if generation == s.saved {
		s.mu.Unlock()
		return nil
	}
	records := Ordered(s.activeRecordsLocked())
	s.mu.Unlock()
	if err := s.opts.Repository.SavePlayerSnapshots(ctx, records); err != nil {
		return err
	}
	collection, err := s.opts.Repository.LoadPlayers(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.saved = generation
	s.mu.Unlock()
	s.applyPreferences(collection)
	return nil
}

func cloneRecord(record Record) Record {
	record.Battery, record.Volume = copyValue(record.Battery), copyValue(record.Volume)
	record.Charging = copyValue(record.Charging)
	return record
}

func sameRecord(a, b Record) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Model == b.Model && a.Alias == b.Alias && a.ShellColour == b.ShellColour &&
		a.SortOrder == b.SortOrder && a.Hidden == b.Hidden && a.Active == b.Active && sameHistoryPreference(a, b) &&
		a.LastCardID == b.LastCardID && a.LastCardVersion == b.LastCardVersion && a.ObservedAt == b.ObservedAt &&
		sameValue(a.Battery, b.Battery) && sameValue(a.Volume, b.Volume) && sameValue(a.Charging, b.Charging)
}

func sameHistoryPreference(a, b Record) bool {
	return a.HistoryPaused == b.HistoryPaused && a.HistoryRevision == b.HistoryRevision
}

func sameValue[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
