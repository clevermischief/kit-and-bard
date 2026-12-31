package storage

import (
	"context"

	"kitandbard/internal/storage/foundationdb"
)

// CheckinState is the persisted foundation record for the opt-in anonymous weekly check-in.
type CheckinState struct {
	Enabled         bool
	InstallID       string
	LastSentAt      int64
	LastStatus      string
	LastPayloadJSON string
}

// CheckinSettings reads the singleton check-in record from the foundation store.
func (s *Store) CheckinSettings(ctx context.Context) (CheckinState, error) {
	row, err := foundationdb.New(s.tenant.read).GetCheckinSettings(ctx)
	if err != nil {
		s.logFailure(ctx, "checkin_read", s.owner, err)
		return CheckinState{}, err
	}
	return CheckinState{
		Enabled:         row.Enabled != 0,
		InstallID:       row.InstallID,
		LastSentAt:      row.LastSentAt,
		LastStatus:      row.LastStatus,
		LastPayloadJSON: row.LastPayloadJson,
	}, nil
}

// SaveCheckinSettings persists the singleton check-in record in the foundation store.
func (s *Store) SaveCheckinSettings(ctx context.Context, state CheckinState) error {
	enabled := int64(0)
	if state.Enabled {
		enabled = 1
	}
	err := foundationdb.New(s.tenant.write).SaveCheckinSettings(ctx, foundationdb.SaveCheckinSettingsParams{
		Enabled:         enabled,
		InstallID:       state.InstallID,
		LastSentAt:      state.LastSentAt,
		LastStatus:      state.LastStatus,
		LastPayloadJson: state.LastPayloadJSON,
	})
	if err != nil {
		s.logFailure(ctx, "checkin_write", s.owner, err)
	}
	return err
}
