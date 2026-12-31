package storage

import (
	"context"
	"database/sql"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/tenantdb"
)

func (s *Store) embargoSettings(ctx context.Context, tx *sql.Tx) (library.EmbargoPolicy, bool, error) {
	if s.owner == "library" {
		row, err := librarydb.New(tx).GetEmbargoSettings(ctx)
		return library.EmbargoPolicy{Scope: row.EmbargoScope, Release: row.EmbargoRelease, Days: row.EmbargoDays}, row.QuarantineDisabled == 0, err
	}
	row, err := tenantdb.New(tx).GetEmbargoSettings(ctx)
	return library.EmbargoPolicy{Scope: row.EmbargoScope, Release: row.EmbargoRelease, Days: row.EmbargoDays}, row.QuarantineDisabled == 0, err
}

func (s *Store) SaveEmbargoPolicy(ctx context.Context, p library.EmbargoPolicy) error {
	args := librarydb.SaveEmbargoPolicyParams{EmbargoScope: p.Scope, EmbargoRelease: p.Release, EmbargoDays: p.Days}
	if s.owner == "library" {
		return librarydb.New(s.tenant.write).SaveEmbargoPolicy(ctx, args)
	}
	return tenantdb.New(s.tenant.write).SaveEmbargoPolicy(ctx, tenantdb.SaveEmbargoPolicyParams(args))
}

func (s *Store) SetCardEmbargo(ctx context.Context, gift library.GiftRef, expected, reveal, now int64) error {
	args := librarydb.SetCardEmbargoParams{CardID: gift.ID, FirstSeen: gift.FirstSeen, Expected: expected, RevealAt: reveal, HeldAt: now}
	var n int64
	var err error
	if s.owner == "library" {
		n, err = librarydb.New(s.tenant.write).SetCardEmbargo(ctx, args)
	} else {
		n, err = tenantdb.New(s.tenant.write).SetCardEmbargo(ctx, tenantdb.SetCardEmbargoParams(args))
	}
	if err == nil && n == 0 {
		return library.ErrCardMissing
	}
	return err
}

func (s *Store) ExpireEmbargoes(ctx context.Context, now int64) error {
	if s.owner == "library" {
		return librarydb.New(s.tenant.write).ExpireEmbargoes(ctx, now)
	}
	return tenantdb.New(s.tenant.write).ExpireEmbargoes(ctx, now)
}
