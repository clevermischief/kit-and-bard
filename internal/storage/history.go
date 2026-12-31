package storage

import (
	"context"

	"kitandbard/internal/actor"
	"kitandbard/internal/history"
	"kitandbard/internal/storage/playersdb"
)

// Both SQLite layouts use this historical code for a remote start observed from the
// beginning. Keep that evidence for grouping, including in databases created before grouping was introduced
// changed the default controller.
const storedRemoteStart = "yoto_inferred"

func storedPlaybackSource(source string) string {
	if source == actor.RemoteStart {
		return storedRemoteStart
	}
	return source
}

func readPlaybackSource(source string) string {
	if source == storedRemoteStart {
		return actor.RemoteStart
	}
	return source
}

func (s *Store) HistoryHeads(ctx context.Context) ([]history.Entry, error) {
	rows, err := playersdb.New(s.tenant.read).HistoryHeads(ctx)
	if err != nil {
		return nil, err
	}
	entries := make([]history.Entry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, history.Entry{ID: row.ID, PlayerID: row.PlayerID, StartedAt: row.StartedAt, EndedAt: row.EndedAt})
	}
	return entries, nil
}

func (s *Store) SaveHistory(ctx context.Context, entries []history.Entry, cutoff int64) error {
	return s.SaveHistoryActivity(ctx, entries, nil, cutoff)
}

func (s *Store) SaveHistoryActivity(ctx context.Context, entries []history.Entry, sends []history.PlaySend, cutoff int64) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	for _, e := range entries {
		if err := q.SaveHistoryEntry(ctx, playersdb.SaveHistoryEntryParams{ID: e.ID, PlayerID: e.PlayerID,
			RecordingRevision: e.RecordingRevision,
			CardID:            e.CardID, ChapterKey: e.ChapterKey, TrackKey: e.TrackKey,
			ChapterTitle: e.ChapterTitle, TrackTitle: e.TrackTitle, StartedAt: e.StartedAt, EndedAt: e.EndedAt, PlaybackSource: storedPlaybackSource(e.Source), SourceStartedAt: e.SourceStartedAt, InsertionObservedAt: e.InsertionObservedAt, PausedAt: e.PausedAt, ResumedAt: e.ResumedAt, PlaySendID: e.PlaySendID,
			BookPlace: storedBookPlace(e.Book)}); err != nil {
			return err
		}
	}
	for _, send := range sends {
		if err := q.SaveHistoryPlaySend(ctx, playersdb.SaveHistoryPlaySendParams{ID: send.ID, PlayerID: send.PlayerID, CardID: send.CardID, SentAt: send.SentAt, RecordingRevision: send.RecordingRevision}); err != nil {
			return err
		}
	}
	if cutoff != 0 {
		if err := q.PruneHistoryPlaySends(ctx, cutoff); err != nil {
			return err
		}
		if err := q.PruneHistory(ctx, cutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}
