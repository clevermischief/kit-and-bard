package storage

import (
	"context"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/storage/playersdb"
)

// Who listened to history entries lives in Players beside history and listener
// profiles; both foreign keys cascade, so pruning history or deleting a profile tidies it.

func (s *Store) HeardBetween(ctx context.Context, from, to time.Time) ([]listeners.Heard, error) {
	rows, err := playersdb.New(s.tenant.read).HistoryListenersBetween(ctx, playersdb.HistoryListenersBetweenParams{FromAt: from.UnixMilli(), ToAt: to.UnixMilli()})
	if err != nil {
		return nil, err
	}
	heard := []listeners.Heard{}
	for _, row := range rows {
		if len(heard) == 0 || heard[len(heard)-1].EntryID != row.EntryID {
			heard = append(heard, listeners.Heard{EntryID: row.EntryID, Listeners: []int64{}})
		}
		if row.ListenerID.Valid {
			last := &heard[len(heard)-1]
			last.Listeners = append(last.Listeners, row.ListenerID.Int64)
		}
	}
	return heard, nil
}

func (s *Store) SaveHeard(ctx context.Context, entries []string, ids []int64, now time.Time) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	for _, entry := range entries {
		if err := saveHeardEntry(ctx, q, entry, ids, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func saveHeardEntry(ctx context.Context, q *playersdb.Queries, entry string, ids []int64, now time.Time) error {
	found, err := q.HistoryEntryExists(ctx, entry)
	if err != nil {
		return err
	}
	if found == 0 {
		return listeners.ErrNotFound
	}
	if err := q.ClearHistoryListeners(ctx, entry); err != nil {
		return err
	}
	if err := q.SetHistoryListeners(ctx, playersdb.SetHistoryListenersParams{EntryID: entry, UpdatedAt: now.UnixMilli()}); err != nil {
		return err
	}
	for _, id := range ids {
		if err := q.LinkHistoryListener(ctx, playersdb.LinkHistoryListenerParams{EntryID: entry, ListenerID: id}); err != nil {
			return err
		}
	}
	return nil
}

// ClaimHeard saves a jukebox child as who listened, only where no answer exists yet and
// the profile is still there: a parent's answer, even "nobody we know", is kept.
func (s *Store) ClaimHeard(ctx context.Context, claims []history.HeardClaim, now time.Time) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	for _, claim := range claims {
		added, err := q.ClaimHistoryListeners(ctx, playersdb.ClaimHistoryListenersParams{UpdatedAt: now.UnixMilli(), EntryID: claim.EntryID, ListenerID: claim.Listener})
		if err != nil {
			return err
		}
		if added == 0 {
			continue
		}
		if err := q.LinkHistoryListener(ctx, playersdb.LinkHistoryListenerParams{EntryID: claim.EntryID, ListenerID: claim.Listener}); err != nil {
			return err
		}
	}
	return tx.Commit()
}
