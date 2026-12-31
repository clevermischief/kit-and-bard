package storage

import (
	"context"
	"database/sql"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/yoto"
)

func (s *Store) loadSharedLibrary(ctx context.Context) (library.Snapshot, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return library.Snapshot{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := librarydb.New(tx)
	rows, err := q.LoadLibraryCards(ctx)
	if err != nil {
		return library.Snapshot{}, err
	}
	at, err := q.LibrarySyncedAt(ctx)
	if err != nil {
		return library.Snapshot{}, err
	}
	policy, enabled, err := s.embargoSettings(ctx, tx)
	if err != nil {
		return library.Snapshot{}, err
	}
	result := library.Snapshot{Cards: make([]yoto.LibraryCard, 0, len(rows)), SyncedAt: at,
		Gifts: make(map[string]library.GiftMembership), QuarantineEnabled: enabled, EmbargoPolicy: policy}
	for _, row := range rows {
		result.Memberships = append(result.Memberships, library.GiftRef{ID: row.CardID, FirstSeen: row.FirstSeen})
		// Baseline members are eligible for an embargo only by explicit parent choice.
		if row.SeenAfter != 0 || row.HoldAfter != 0 {
			result.Gifts[row.CardID] = library.GiftMembership{
				FirstSeen: row.FirstSeen, ReportedAddedAt: optionalInt(row.AddedAt),
				RevealAt: row.EmbargoAt, Held: row.GiftReleased == 0, Addition: row.SeenAfter != 0,
			}
		}
		result.Cards = append(result.Cards, yoto.LibraryCard{ID: row.CardID, Title: row.Title,
			CoverURL: row.CoverUrl, Author: row.Author, Series: row.Series, Description: row.Description, Kind: row.Kind,
			Duration: optionalInt(row.Duration), AddedAt: optionalInt(row.EarliestAddedAt), ChangedAt: optionalInt(row.ChangedAt)})
	}
	return result, tx.Commit()
}

func (s *Store) saveSharedLibrary(ctx context.Context, snapshot library.Snapshot) error {
	if err := validateLibrarySnapshot(snapshot); err != nil {
		return err
	}
	if err := acquireLibrary(ctx, s.libraryGate); err != nil {
		return err
	}
	defer releaseLibrary(s.libraryGate)
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := librarydb.New(tx)
	previous, err := q.LibrarySyncedAt(ctx)
	if err != nil {
		return err
	}
	policy, enabled, err := s.embargoSettings(ctx, tx)
	if err != nil {
		return err
	}
	if err := q.DeactivateLibraryCards(ctx); err != nil {
		return err
	}
	for _, card := range snapshot.Cards {
		released, revealAt := policy.InitialEmbargo(card, previous, snapshot.SyncedAt, enabled)
		added := library.EarliestAdded(card, snapshot.SyncedAt)
		if err := q.InsertLibraryCard(ctx, librarydb.InsertLibraryCardParams{CardID: card.ID, Title: card.Title,
			CoverUrl: card.CoverURL, Author: card.Author, Series: card.Series, Description: card.Description, Kind: card.Kind,
			Duration: nullableInt(card.Duration), AddedAt: nullableInt(card.AddedAt), ChangedAt: nullableInt(card.ChangedAt),
			EarliestAddedAt: nullableInt(&added), FirstSeen: snapshot.SyncedAt, SeenAfter: previous,
			GiftReleased: released, EmbargoAt: revealAt,
		}); err != nil {
			return err
		}
	}
	if err := q.PruneLibraryCards(ctx); err != nil {
		return err
	}
	if err := q.SaveLibrarySyncedAt(ctx, snapshot.SyncedAt); err != nil {
		return err
	}
	return tx.Commit()
}
