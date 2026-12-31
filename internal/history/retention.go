package history

import (
	"context"
	"errors"
	"time"
)

type RetentionStore interface {
	HistoryRetention(context.Context) (int, error)
	PutHistoryRetention(context.Context, int) error
}

// The production store commits History settings and dependent battery-context
// expiry together. Small independent repositories can retain the base contract.
type RetentionApplier interface {
	ApplyHistoryRetention(context.Context, int, int, time.Time) error
}

type RetentionPolicy struct {
	Days         int    `json:"days"`
	Source       string `json:"source"`
	FallbackDays int    `json:"fallback_days"`
}

// Zero Days removes the saved override. Expected prevents stale Settings saves.
type RetentionChange struct {
	Days              int             `json:"days"`
	Expected          RetentionPolicy `json:"expected"`
	ConfirmShortening bool            `json:"confirm_shortening"`
}

var (
	ErrRetentionInvalid      = errors.New("invalid history retention")
	ErrRetentionConflict     = errors.New("history retention changed")
	ErrRetentionConfirmation = errors.New("shorter history retention requires confirmation")
)

func (s *Service) loadRetention(ctx context.Context, store RetentionStore, fallback int) error {
	s.policyStore = store
	s.policy = RetentionPolicy{Days: fallback, Source: "fallback", FallbackDays: fallback}
	if store == nil {
		return nil
	}
	days, err := store.HistoryRetention(ctx)
	if err != nil {
		return err
	}
	if days < 0 || days > 3650 {
		return ErrRetentionInvalid
	}
	if days != 0 {
		s.policy.Days, s.policy.Source = days, "settings"
	}
	s.retention = time.Duration(s.policy.Days) * 24 * time.Hour
	return nil
}

func (s *Service) Retention() RetentionPolicy {
	s.writer.Lock()
	defer s.writer.Unlock()
	return s.policy
}

// Serialize policy saves with pruning. A failed save never changes runtime policy.
// The next successful collector flush applies the cutoff, then resumes daily pruning.
func (s *Service) ConfigureRetention(ctx context.Context, change RetentionChange) (RetentionPolicy, error) {
	s.writer.Lock()
	defer s.writer.Unlock()
	if change.Days < 0 || change.Days > 3650 {
		return s.policy, ErrRetentionInvalid
	}
	if change.Expected != s.policy {
		return s.policy, ErrRetentionConflict
	}
	next := RetentionPolicy{Days: change.Days, Source: "settings", FallbackDays: s.policy.FallbackDays}
	if next.Days == 0 {
		next.Days, next.Source = next.FallbackDays, "fallback"
	}
	if next.Days < s.policy.Days && !change.ConfirmShortening {
		return s.policy, ErrRetentionConfirmation
	}
	if s.policyStore == nil {
		return s.policy, errors.New("history retention storage unavailable")
	}
	if err := s.saveRetention(ctx, change.Days, next.Days); err != nil {
		return s.policy, err
	}
	s.policy = next
	s.retention = time.Duration(next.Days) * 24 * time.Hour
	s.nextPrune = time.Time{}
	return s.policy, nil
}

func (s *Service) saveRetention(ctx context.Context, override, effective int) error {
	if store, ok := s.policyStore.(RetentionApplier); ok {
		return store.ApplyHistoryRetention(ctx, override, effective, s.now())
	}
	return s.policyStore.PutHistoryRetention(ctx, override)
}
