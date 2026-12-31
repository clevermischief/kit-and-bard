package storage

import (
	"context"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/cardhistory"
	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
)

// CardVersions maps each known own card to the change time recorded with it, so the
// index can skip cards Yoto has not changed since.
func (s *Store) CardVersions(ctx context.Context) (map[string]time.Time, error) {
	rows, err := studiodb.New(s.tenant.read).MYOCardVersions(ctx)
	if err != nil {
		return nil, err
	}
	versions := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		versions[row.CardID] = time.UnixMilli(row.UpdatedAt)
	}
	return versions, nil
}

// SaveIndexedCard records one own card as read from Yoto, replacing its tracks in card
// order. A card made here keeps that mark.
func (s *Store) SaveIndexedCard(ctx context.Context, now time.Time, card studio.IndexedCard) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	if card.Editable && len(card.Body) > 0 {
		if err := appendRevision(ctx, q, cardhistory.Entry{CardID: card.ID, Body: card.Body, Source: "sync", ChangedAt: card.UpdatedAt.UnixMilli(), ObservedAt: now.UnixMilli()}); err != nil {
			return err
		}
	}
	if err := q.SaveIndexedMYOCard(ctx, studiodb.SaveIndexedMYOCardParams{CardID: card.ID, Title: card.Title, Body: string(card.Body),
		UpdatedAt: max(card.UpdatedAt.UnixMilli(), 0), IndexedAt: now.UnixMilli(), CoverUrl: card.CoverURL, Editable: flagInt(card.Editable)}); err != nil {
		return err
	}
	if err := q.DeleteMYOTracks(ctx, card.ID); err != nil {
		return err
	}
	for i, t := range card.Tracks {
		row := studiodb.InsertMYOTrackParams{CardID: card.ID, Position: int64(i), Chapter: int64(t.Chapter), ChapterKey: t.ChapterKey,
			ChapterTitle: t.ChapterTitle, Label: t.Label, TrackKey: t.TrackKey, Title: t.Title, Kind: "stream", StreamUrl: t.StreamURL,
			Icon: t.Icon, IconUrl: t.IconURL}
		if a := t.Audio; a != nil {
			row.Kind, row.Sha256, row.Format, row.Channels, row.Duration, row.FileSize = "audio", a.SHA256, a.Format, a.Channels, a.Duration, a.FileSize
		}
		if err := q.InsertMYOTrack(ctx, row); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ForgetCard removes a card deleted in the Yoto app, with its tracks.
func (s *Store) ForgetCard(ctx context.Context, cardID string) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	if err := q.DeleteMYOTracks(ctx, cardID); err != nil {
		return err
	}
	if err := q.DeleteMYOCard(ctx, cardID); err != nil {
		return err
	}
	return tx.Commit()
}

// LibraryCards lists the own cards by title, each with its tracks in card order.
func (s *Store) LibraryCards(ctx context.Context) ([]studio.LibraryCard, error) {
	q := studiodb.New(s.tenant.read)
	rows, err := q.ListLibraryCards(ctx)
	if err != nil {
		return nil, err
	}
	tracks, err := q.ListMYOTracks(ctx)
	if err != nil {
		return nil, err
	}
	summaries, err := q.RevisionSummaries(ctx)
	if err != nil {
		return nil, err
	}
	heads := make(map[string]studiodb.RevisionSummariesRow, len(summaries))
	for _, r := range summaries {
		heads[r.CardID] = r
	}
	byCard := map[string][]studio.LibraryTrack{}
	for _, t := range tracks {
		byCard[t.CardID] = append(byCard[t.CardID], libraryTrack(t))
	}
	cards := make([]studio.LibraryCard, 0, len(rows))
	for _, r := range rows {
		h := heads[r.CardID]
		delete(heads, r.CardID)
		cards = append(cards, studio.LibraryCard{RevisionCount: h.Revision, ChangedAt: h.ChangedAt, HasDraft: h.Drafted, ExternalChanges: h.ExternalChanges, ID: r.CardID, Title: r.Title, CoverURL: r.CoverUrl, UpdatedAt: time.UnixMilli(r.UpdatedAt),
			MadeHere: r.MadeHere == 1, Editable: r.Editable == 1, Undo: h.Revision > 1, Tracks: byCard[r.CardID]})
	}
	for _, h := range summaries {
		if _, gone := heads[h.CardID]; gone {
			cards = append(cards, studio.LibraryCard{ID: h.CardID, Title: h.Title, Archived: true, RevisionCount: h.Revision, ChangedAt: h.ChangedAt, ExternalChanges: h.ExternalChanges})
		}
	}
	return cards, nil
}

func libraryTrack(t studiodb.MyoTrack) studio.LibraryTrack {
	track := studio.LibraryTrack{Chapter: int(t.Chapter), ChapterKey: t.ChapterKey, ChapterTitle: t.ChapterTitle, Label: t.Label,
		TrackKey: t.TrackKey, Title: t.Title, StreamURL: t.StreamUrl, Icon: t.Icon, IconURL: t.IconUrl}
	if t.Kind == "audio" && t.Sha256 != "" {
		track.Audio = &builder.AudioRef{SHA256: t.Sha256, Format: t.Format, Channels: t.Channels, Duration: t.Duration, FileSize: t.FileSize}
	}
	return track
}

func flagInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// DraftForCard finds the newest draft editing or made from a card, so a card is never edited
// in two drafts at once.
func (s *Store) DraftForCard(ctx context.Context, cardID string) (studio.Draft, bool, error) {
	rows, err := studiodb.New(s.tenant.read).DraftForCard(ctx, cardID)
	if err != nil || len(rows) == 0 {
		return studio.Draft{}, false, err
	}
	d, err := studioDraftRow(rows[0].ID, rows[0].Revision, rows[0].Body, rows[0].UpdatedAt)
	return d, err == nil, err
}
