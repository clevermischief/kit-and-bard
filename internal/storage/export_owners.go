package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/storage/playersdb"
)

// ownerExports borrows enabled owner readers. The storage lifecycle owns their
// pools. It neither opens files nor creates private Players/account state.
// Runtime binds the selected pools after validating the active layout.
type ownerExports struct {
	library *sql.DB
	players *sql.DB
}

// LibraryExports supplies only library projections, including when the physical
// runtime is still combined. No Players reader is passed to this capability.
func (s *Store) LibraryExports() instanceexport.Source {
	return ownerExports{library: s.tenant.read}
}

func (s ownerExports) ExportCatalog() instanceexport.ExportCatalog {
	return instanceexport.OwnerCatalog(s.players != nil)
}

func (s ownerExports) ExportSnapshot(ctx context.Context, selected []string, now func() time.Time) (instanceexport.Snapshot, error) {
	if err := (instanceexport.Selection{Scope: "combined", Sections: selected}).ValidateAgainst(s.ExportCatalog()); err != nil {
		return instanceexport.Snapshot{}, err
	}
	snapshot := instanceexport.Snapshot{StartedAt: now().UnixMilli(), Consistency: instanceexport.OwnerConsistency, Sections: make(map[string]json.RawMessage)}
	readers, owners, err := s.pin(ctx, selected, now)
	if err != nil {
		return instanceexport.Snapshot{}, err
	}
	defer func() {
		for _, owner := range owners {
			_ = owner.tx.Rollback()
		}
	}()
	remaining := instanceexport.MaxBytes - (64 << 10)
	for _, id := range selected {
		raw, err := exportSection(ctx, readers, id, remaining, snapshot.StartedAt)
		if err != nil {
			return instanceexport.Snapshot{}, err
		}
		snapshot.Sections[id] = raw
		remaining -= len(raw)
	}
	for _, owner := range owners {
		if err := owner.tx.Commit(); err != nil {
			return instanceexport.Snapshot{}, err
		}
		owner.boundary.CompletedAt = now().UnixMilli()
		snapshot.OwnerSnapshots = append(snapshot.OwnerSnapshots, owner.boundary)
	}
	snapshot.CompletedAt = now().UnixMilli()
	return snapshot, nil
}

type pinnedExportOwner struct {
	tx       *sql.Tx
	boundary instanceexport.OwnerSnapshot
}

func (s ownerExports) pin(ctx context.Context, selected []string, now func() time.Time) (exportReaders, []pinnedExportOwner, error) {
	readers := exportReaders{}
	owners := make([]pinnedExportOwner, 0, 2)
	for _, request := range []struct {
		owner  string
		db     *sql.DB
		needed bool
	}{
		{"players", s.players, instanceexport.NeedsPlayers(selected)},
		{"shared", s.library, instanceexport.NeedsLibrary(selected)},
	} {
		owner, db, needed := request.owner, request.db, request.needed
		if !needed {
			continue
		}
		pinned, err := pinExportOwner(ctx, db, owner, now)
		if err != nil {
			for _, previous := range owners {
				_ = previous.tx.Rollback()
			}
			return exportReaders{}, nil, err
		}
		owners = append(owners, pinned)
		if owner == "players" {
			readers.players = playersdb.New(pinned.tx)
		} else {
			readers.library = librarydb.New(pinned.tx)
		}
	}
	return readers, owners, nil
}

func pinExportOwner(ctx context.Context, db *sql.DB, owner string, now func() time.Time) (pinnedExportOwner, error) {
	boundary := instanceexport.OwnerSnapshot{Owner: owner, StartedAt: now().UnixMilli()}
	if db == nil {
		return pinnedExportOwner{}, errors.New("export owner unavailable")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return pinnedExportOwner{}, err
	}
	if owner == "players" {
		_, err = playersdb.New(tx).ExportSnapshotAnchor(ctx)
	} else {
		_, err = librarydb.New(tx).ExportLibraryAnchor(ctx)
	}
	if err != nil {
		return pinnedExportOwner{}, errors.Join(err, tx.Rollback())
	}
	return pinnedExportOwner{tx: tx, boundary: boundary}, nil
}
