package storage

import (
	"context"
	"encoding/json"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/playersdb"
	"kitandbard/internal/yoto"
)

// PlayerLibrary composes shared metadata with Players-owned upstream usage dates.
// Neither the shared store nor metadata-only consumers receive a Players reader.
// Library and usage commits have independent boundaries, like report/export reads.
type PlayerLibrary struct {
	library, players *Store
}

func (p *PlayerLibrary) LoadLibrary(ctx context.Context) (library.Snapshot, error) {
	snapshot, err := p.library.LoadLibrary(ctx)
	if err != nil || p.library.owner == "" {
		return snapshot, err
	}
	ids := make([]string, 0, len(snapshot.Cards))
	for _, card := range snapshot.Cards {
		ids = append(ids, card.ID)
	}
	usage, err := p.cardUsage(ctx, ids)
	if err != nil {
		return library.Snapshot{}, err
	}
	for i := range snapshot.Cards {
		snapshot.Cards[i].PlayedAt = usage[snapshot.Cards[i].ID]
	}
	return snapshot, nil
}

// SaveLibrary validates the complete input before either commit. Metadata is
// committed first; any subsequent usage failure is returned, never reported as
// an atomic successful sync. Retrying the same upstream snapshot is idempotent.
func (p *PlayerLibrary) SaveLibrary(ctx context.Context, snapshot library.Snapshot) error {
	if p.library.owner != "" {
		if err := acquireLibrary(ctx, p.library.librarySyncGate); err != nil {
			return err
		}
		defer releaseLibrary(p.library.librarySyncGate)
	}
	if err := p.library.SaveLibrary(ctx, snapshot); err != nil {
		return err
	}
	if p.library.owner == "" {
		return nil
	}
	tx, err := p.players.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	ids := make([]string, 0, len(snapshot.Cards))
	for _, card := range snapshot.Cards {
		ids = append(ids, card.ID)
		if card.PlayedAt == nil {
			err = q.ClearLibraryCardUsage(ctx, card.ID)
		} else {
			err = q.SetLibraryCardUsage(ctx, playersdb.SetLibraryCardUsageParams{CardID: card.ID, PlayedAt: *card.PlayedAt})
		}
		if err != nil {
			return err
		}
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	if err := q.PruneLibraryCardUsage(ctx, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *PlayerLibrary) LoadLibraryContents(ctx context.Context, version int64) (library.ContentIndex, error) {
	return p.library.LoadLibraryContents(ctx, version)
}

func (p *PlayerLibrary) CachedCardDetail(ctx context.Context, id string, version int64) (yoto.CardDetail, bool, error) {
	detail, found, err := p.library.CachedCardDetail(ctx, id, version)
	if err != nil || !found || p.library.owner == "" {
		return detail, found, err
	}
	usage, err := p.cardUsage(ctx, []string{id})
	if err != nil {
		return yoto.CardDetail{}, false, err
	}
	detail.Card.PlayedAt = usage[id]
	return detail, true, nil
}

func (p *PlayerLibrary) SaveCardDetail(ctx context.Context, id string, version int64, detail yoto.CardDetail) error {
	return p.library.SaveCardDetail(ctx, id, version, detail)
}

func (p *PlayerLibrary) cardUsage(ctx context.Context, ids []string) (map[string]*int64, error) {
	result := make(map[string]*int64)
	if len(ids) == 0 {
		return result, ctx.Err()
	}
	tx, err := p.players.tenant.read.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	for start := 0; start < len(ids); start += 256 {
		raw, err := json.Marshal(ids[start:min(start+256, len(ids))])
		if err != nil {
			return nil, err
		}
		rows, err := q.LibraryCardUsage(ctx, string(raw))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			value := row.PlayedAt
			result[row.CardID] = &value
		}
	}
	return result, tx.Commit()
}
