package library

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/yoto"
)

type EmbargoStore interface {
	SaveEmbargoPolicy(context.Context, EmbargoPolicy) error
	SetCardEmbargo(context.Context, GiftRef, int64, int64, int64) error
	ExpireEmbargoes(context.Context, int64) error
}

// EmbargoPolicy is copied to a new membership at sync. Later edits affect future additions.
type EmbargoPolicy struct {
	Scope   string `json:"scope"`
	Release string `json:"release"`
	Days    int64  `json:"days"`
}

func (p EmbargoPolicy) Valid() bool {
	return (p.Scope == "official" || p.Scope == "myo" || p.Scope == "all") &&
		(p.Release == "play" || p.Release == "manual" || p.Release == "delay") && p.Days >= 1 && p.Days <= 3650
}

// InitialEmbargo returns the stored release flag and deadline. A negative deadline
// means only an explicit release; zero allows confirmed playback to lift the embargo.
func (p EmbargoPolicy) InitialEmbargo(card yoto.LibraryCard, previous, seen int64, enabled bool) (int64, int64) {
	if previous == 0 || !enabled || (p.Scope != "all" && p.Scope != card.Kind) {
		return 1, 0
	}
	switch p.Release {
	case "manual":
		return 0, -1
	case "delay":
		start := seen
		if card.AddedAt != nil {
			start = *card.AddedAt
		}
		due := start + p.Days*int64(24*time.Hour/time.Millisecond)
		if due <= seen {
			return 1, 0
		}
		return 0, min(due, int64(253402300799999)) // Last representable library timestamp.
	default:
		return 0, 0
	}
}

func (s *Service) SaveEmbargoPolicy(ctx context.Context, p EmbargoPolicy) error {
	if s.opts.Embargo == nil || !p.Valid() {
		return errors.New("invalid embargo settings")
	}
	if s.version.Load() != s.opts.AccountVersion() {
		return ErrAccountChanged
	}
	return s.opts.Embargo.SaveEmbargoPolicy(ctx, p)
}

func (s *Service) SetCardEmbargo(ctx context.Context, gift GiftRef, expected, reveal int64) error {
	now := s.opts.Now().UnixMilli()
	if s.opts.Embargo == nil || reveal < -1 || reveal > 0 && reveal <= now {
		return errors.New("invalid reveal time")
	}
	if s.version.Load() != s.opts.AccountVersion() {
		return ErrAccountChanged
	}
	s.clearDetails()
	if err := s.opts.Embargo.SetCardEmbargo(ctx, gift, expected, reveal, now); err != nil {
		return err
	}
	s.Wake()
	_, err := s.Current(ctx)
	return err
}

func (s *Service) loadEmbargoSnapshot(ctx context.Context) (Snapshot, error) {
	snapshot, err := s.opts.Repository.LoadLibrary(ctx)
	if err != nil || s.opts.Embargo == nil {
		return snapshot, err
	}
	var earliest int64
	for _, gift := range snapshot.Gifts {
		if gift.Held && gift.RevealAt > 0 && (earliest == 0 || gift.RevealAt < earliest) {
			earliest = gift.RevealAt
		}
	}
	s.nextExpiry.Store(earliest)
	now := s.opts.Now().UnixMilli()
	if earliest == 0 || earliest > now {
		return snapshot, nil
	}
	if s.version.Load() != s.opts.AccountVersion() {
		return Snapshot{}, ErrAccountChanged
	}
	if err := s.opts.Embargo.ExpireEmbargoes(ctx, now); err != nil {
		return Snapshot{}, err
	}
	// Leave the elapsed deadline armed until the next read computes the new earliest one.
	return s.opts.Repository.LoadLibrary(ctx)
}
