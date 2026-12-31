package listenreport

import (
	"context"
	"errors"
	"time"
)

// Preferences reads and keeps the parent's settings for each connected service, apart from
// the reporter, so Settings works on a Studio-only install too.
type Preferences struct {
	Store interface {
		ReportSettings(ctx context.Context) ([]Settings, error)
		SaveReportSettings(ctx context.Context, s Settings, now time.Time) error
	}
	Now func() time.Time
}

// For is one connection's settings: everything off until the parent turns it on.
func (p Preferences) For(ctx context.Context, connection int64) (Settings, error) {
	if p.Store == nil {
		return Settings{}, errors.New("listening report settings unavailable")
	}
	all, err := p.Store.ReportSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	for _, s := range all {
		if s.Connection == connection {
			return s, nil
		}
	}
	return Settings{Connection: connection, Who: map[int64]string{}}, nil
}

// Save keeps one connection's settings.
func (p Preferences) Save(ctx context.Context, s Settings) error {
	if !s.Valid() {
		return ErrInvalid
	}
	if s.Who == nil {
		s.Who = map[int64]string{}
	}
	return p.Store.SaveReportSettings(ctx, s, p.Now())
}
