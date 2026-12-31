package listeners

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Who listened to a history entry. The dashboard guesses from the children linked to
// the entry's player; a parent's correction is saved here. Corrections are a record for the
// family only and are never read for picks or anything pooled.

// MaxHeardEntries bounds one save: a listening session is a handful of history entries.
const MaxHeardEntries = 200

// maxHeardSpan bounds one read to about a month of history.
const maxHeardSpan = 32 * 24 * time.Hour

// HeardStore keeps the corrections, in the Players store beside history.
type HeardStore interface {
	HeardBetween(ctx context.Context, from, to time.Time) ([]Heard, error)
	SaveHeard(ctx context.Context, entries []string, listeners []int64, now time.Time) error
}

// Heard is one history entry's saved listeners; an empty list means nobody the household knows.
type Heard struct {
	EntryID   string  `json:"entry_id"`
	Listeners []int64 `json:"listeners"`
}

// ErrNoHeard means this server keeps no corrections.
var ErrNoHeard = errors.New("who listened is unavailable")

// HeardBetween returns the corrections for entries that started in [from, to).
func (s *Service) HeardBetween(ctx context.Context, from, to time.Time) ([]Heard, error) {
	if s.opts.Heard == nil {
		return nil, ErrNoHeard
	}
	if !from.Before(to) || to.Sub(from) > maxHeardSpan {
		return nil, ErrInvalid
	}
	return s.opts.Heard.HeardBetween(ctx, from, to)
}

// SaveHeard sets the same listeners on every entry of one session. The entries must exist
// (the store answers ErrNotFound) and so must the listeners.
func (s *Service) SaveHeard(ctx context.Context, entries []string, ids []int64, now time.Time) error {
	if s.opts.Heard == nil {
		return ErrNoHeard
	}
	entries = slices.Compact(slices.Sorted(slices.Values(entries)))
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(entries) == 0 || len(entries) > MaxHeardEntries || len(ids) > MaxProfiles ||
		slices.ContainsFunc(entries, func(id string) bool { return id == "" || len(id) > 128 }) {
		return ErrInvalid
	}
	overview, err := s.opts.Store.ListenerOverview(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !slices.ContainsFunc(overview.Listeners, func(p Listener) bool { return p.ID == id }) {
			return ErrInvalid
		}
	}
	return s.opts.Heard.SaveHeard(ctx, entries, ids, now)
}
