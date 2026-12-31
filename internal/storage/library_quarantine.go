package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/tenantdb"
)

func (s *Store) SetQuarantine(ctx context.Context, enabled bool) error {
	var disabled int64
	if !enabled {
		disabled = 1
	}
	if s.owner == "library" {
		return librarydb.New(s.tenant.write).SetLibraryQuarantineDisabled(ctx, disabled)
	}
	return tenantdb.New(s.tenant.write).SetLibraryQuarantineDisabled(ctx, disabled)
}

func (s *Store) ReleaseGifts(ctx context.Context, gifts []library.GiftRef) error {
	return s.changeGiftHolds(ctx, gifts, 0)
}

func (s *Store) HoldGifts(ctx context.Context, gifts []library.GiftRef, at int64) error {
	return s.changeGiftHolds(ctx, gifts, at)
}

func (s *Store) changeGiftHolds(ctx context.Context, gifts []library.GiftRef, heldAt int64) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, gift := range gifts {
		n, err := s.changeGiftHold(ctx, tx, gift, heldAt)
		if err != nil {
			return err
		}
		if n == 0 {
			return library.ErrCardMissing
		}
	}
	return tx.Commit()
}

func (s *Store) changeGiftHold(ctx context.Context, tx *sql.Tx, gift library.GiftRef, heldAt int64) (int64, error) {
	if heldAt > 0 {
		if s.owner == "library" {
			return librarydb.New(tx).HoldLibraryGift(ctx, librarydb.HoldLibraryGiftParams{CardID: gift.ID, FirstSeen: gift.FirstSeen, HeldAt: heldAt})
		}
		return tenantdb.New(tx).HoldLibraryGift(ctx, tenantdb.HoldLibraryGiftParams{CardID: gift.ID, FirstSeen: gift.FirstSeen, HeldAt: heldAt})
	}
	if s.owner == "library" {
		return librarydb.New(tx).ReleaseLibraryGift(ctx, librarydb.ReleaseLibraryGiftParams{CardID: gift.ID, FirstSeen: gift.FirstSeen})
	}
	return tenantdb.New(tx).ReleaseLibraryGift(ctx, tenantdb.ReleaseLibraryGiftParams{CardID: gift.ID, FirstSeen: gift.FirstSeen})
}

func (s *Store) ReleasePlayedGifts(ctx context.Context, plays map[string]int64) (bool, error) {
	if len(plays) == 0 {
		return false, nil
	}
	raw, err := json.Marshal(plays)
	if err != nil {
		return false, err
	}
	var count int64
	if s.owner == "library" {
		count, err = librarydb.New(s.tenant.write).ReleasePlayedGifts(ctx, string(raw))
	} else {
		count, err = tenantdb.New(s.tenant.write).ReleasePlayedGifts(ctx, string(raw))
	}
	return count > 0, err
}
