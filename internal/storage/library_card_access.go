package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"kitandbard/internal/storage/librarydb"
)

// LibraryCardAccess is the cached metadata permitted for local card admission.
// It contains no Players state, listening dates, credentials or audio.
type LibraryCardAccess struct {
	ID, Title        string
	Pinned, Archived bool
}

// CardAdmission is consumed by Players while its own transaction commits. The
// callback must not call back into library mutation or admission methods.
type CardAdmission interface {
	WithLibraryCards(context.Context, []string, func(context.Context, []LibraryCardAccess) error) error
}

type LibraryAdmission struct {
	read *sql.DB
	gate chan struct{}
}

func (s *Store) LibraryAdmission() *LibraryAdmission {
	return &LibraryAdmission{read: s.tenant.read, gate: s.libraryGate}
}

// WithLibraryCards keeps membership/pins/visibility stable through the callback.
// A nil selection means all current cards. SQL readers close before the callback
// so combined mode works even with one reader connection. No provider work runs.
func (a *LibraryAdmission) WithLibraryCards(ctx context.Context, ids []string, apply func(context.Context, []LibraryCardAccess) error) error {
	if err := acquireLibrary(ctx, a.gate); err != nil {
		return err
	}
	defer releaseLibrary(a.gate)
	if len(ids) > 10000 {
		return errors.New("card admission selection exceeds limit")
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows, err := librarydb.New(a.read).AdmissionCards(ctx, librarydb.AdmissionCardsParams{AllCards: boolInt(ids == nil), CardIds: string(raw)})
	if err != nil {
		return err
	}
	if len(rows) > 10000 {
		return errors.New("card admission library exceeds limit")
	}
	cards := make([]LibraryCardAccess, 0, len(rows))
	for _, row := range rows {
		cards = append(cards, LibraryCardAccess{ID: row.CardID, Title: row.Title, Pinned: row.Pinned != 0, Archived: row.Archived != 0})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return apply(ctx, cards)
}

func acquireLibrary(ctx context.Context, gate chan struct{}) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if gate == nil {
		return errors.New("library admission gate is required")
	}
	select {
	case gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			releaseLibrary(gate)
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func releaseLibrary(gate chan struct{}) { <-gate }
