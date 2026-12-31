package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"kitandbard/internal/cardhistory"
	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
)

// The MYO builder's drafts, reusable audio and made cards in the Studio store.
// Times are Unix milliseconds. A draft's card_id column is its first made card, '' until
// one is made.

func draftWriteError(err error) error {
	var failure *sqlite.Error
	if errors.As(err, &failure) && failure.Code()&0xff == sqlite3.SQLITE_FULL {
		return errors.Join(studio.ErrDraftFull, err)
	}
	return err
}

func studioDraftRow(id, revision int64, body string, updatedAt int64) (studio.Draft, error) {
	d := studio.Draft{ID: id, Revision: revision, UpdatedAt: time.UnixMilli(updatedAt)}
	if err := json.Unmarshal([]byte(body), &d.Body); err != nil {
		return studio.Draft{}, errors.New("invalid MYO draft body")
	}
	return d, nil
}

func studioDraftBody(b studio.Body) (body, cardID string, err error) {
	raw, err := json.Marshal(b)
	switch {
	case b.Edit != nil:
		cardID = b.Edit.CardID
	case len(b.Cards) > 0:
		cardID = b.Cards[0]
	}
	return string(raw), cardID, err
}

func (s *Store) CreateDraft(ctx context.Context, now time.Time, b studio.Body) (studio.Draft, error) {
	body, cardID, err := studioDraftBody(b)
	if err != nil {
		return studio.Draft{}, err
	}
	id, err := studiodb.New(s.tenant.write).CreateDraft(ctx, studiodb.CreateDraftParams{CardID: cardID, Body: body, Now: now.UnixMilli()})
	if err != nil {
		return studio.Draft{}, draftWriteError(err)
	}
	return studio.Draft{ID: id, Revision: 1, UpdatedAt: time.UnixMilli(now.UnixMilli()), Body: b}, nil
}

func (s *Store) Draft(ctx context.Context, id int64) (studio.Draft, error) {
	row, err := studiodb.New(s.tenant.read).Draft(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return studio.Draft{}, studio.ErrNotFound
	}
	if err != nil {
		return studio.Draft{}, err
	}
	return studioDraftRow(row.ID, row.Revision, row.Body, row.UpdatedAt)
}

func (s *Store) Drafts(ctx context.Context, limit int) ([]studio.Draft, error) {
	rows, err := studiodb.New(s.tenant.read).ListDrafts(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	all := make([]studio.Draft, 0, len(rows))
	for _, row := range rows {
		d, err := studioDraftRow(row.ID, row.Revision, row.Body, row.UpdatedAt)
		if err != nil {
			return nil, err
		}
		all = append(all, d)
	}
	return all, nil
}

// UpdateDraft saves d if its revision is still the stored one, and returns it with the
// next revision.
func (s *Store) UpdateDraft(ctx context.Context, now time.Time, d studio.Draft) (studio.Draft, error) {
	body, cardID, err := studioDraftBody(d.Body)
	if err != nil {
		return studio.Draft{}, draftWriteError(err)
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return studio.Draft{}, draftWriteError(err)
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	n, err := q.UpdateDraft(ctx, studiodb.UpdateDraftParams{Body: body, CardID: cardID, Now: now.UnixMilli(), ID: d.ID, Revision: d.Revision})
	if err == nil && n == 0 {
		err = studioDraftMissing(ctx, q, d.ID)
	}
	if err != nil {
		return studio.Draft{}, draftWriteError(err)
	}
	d.Revision++
	d.UpdatedAt = time.UnixMilli(now.UnixMilli())
	return d, draftWriteError(tx.Commit())
}

func (s *Store) DeleteDraft(ctx context.Context, id, revision int64) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	n, err := q.DeleteDraft(ctx, studiodb.DeleteDraftParams{ID: id, Revision: revision})
	if err == nil && n == 0 {
		err = studioDraftMissing(ctx, q, id)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// studioDraftMissing tells a changed draft from a deleted one after a guarded write
// touched no row.
func studioDraftMissing(ctx context.Context, q *studiodb.Queries, id int64) error {
	n, err := q.DraftExists(ctx, id)
	switch {
	case err != nil:
		return err
	case n == 0:
		return studio.ErrNotFound
	default:
		return studio.ErrConflict
	}
}

func (s *Store) SaveAudio(ctx context.Context, a studio.Audio) error {
	loudnorm := int64(0)
	if a.Loudnorm {
		loudnorm = 1
	}
	return studiodb.New(s.tenant.write).SaveAudioRef(ctx, studiodb.SaveAudioRefParams{Sha256: a.SHA256, Format: a.Format,
		Channels: a.Channels, Duration: a.Duration, FileSize: a.FileSize, Loudnorm: loudnorm, Title: a.Title,
		Source: a.Source, SourceCardID: a.SourceCard, AddedAt: a.AddedAt.UnixMilli()})
}

func (s *Store) Audio(ctx context.Context, limit int) ([]studio.Audio, error) {
	rows, err := studiodb.New(s.tenant.read).ListAudioRefs(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	all := make([]studio.Audio, 0, len(rows))
	for _, row := range rows {
		a := studio.Audio{Title: row.Title, Source: row.Source, SourceCard: row.SourceCardID, AddedAt: time.UnixMilli(row.AddedAt)}
		a.SHA256, a.Format, a.Channels = row.Sha256, row.Format, row.Channels
		a.Duration, a.FileSize, a.Loudnorm = row.Duration, row.FileSize, row.Loudnorm == 1
		all = append(all, a)
	}
	return all, nil
}

// SaveCard records a card made in Studio with its body as pushed to Yoto.
func (s *Store) SaveCard(ctx context.Context, now time.Time, cardID, title string, body []byte) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	if err = appendRevision(ctx, q, cardhistory.Entry{CardID: cardID, Source: "studio", ChangedAt: now.UnixMilli(), ObservedAt: now.UnixMilli(), Body: body}); err != nil {
		return err
	}
	if err = q.SaveMYOCard(ctx, studiodb.SaveMYOCardParams{CardID: cardID, Title: title,
		Body: string(body), MadeHere: 1, UpdatedAt: now.UnixMilli(), IndexedAt: now.UnixMilli()}); err != nil {
		return err
	}
	return tx.Commit()
}
