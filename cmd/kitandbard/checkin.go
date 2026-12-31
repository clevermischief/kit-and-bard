package main

import (
	"context"
	"crypto/rand"
	"log/slog"
	"runtime"
	"time"

	"kitandbard/internal/checkin"
	"kitandbard/internal/storage"
)

type foundationCheckinStore struct {
	store *storage.Store
}

func (f foundationCheckinStore) Load(ctx context.Context) (checkin.Record, error) {
	st, err := f.store.CheckinSettings(ctx)
	if err != nil {
		return checkin.Record{}, err
	}
	return checkin.Record{
		Enabled:         st.Enabled,
		InstallID:       st.InstallID,
		LastSentAt:      st.LastSentAt,
		LastStatus:      st.LastStatus,
		LastPayloadJSON: st.LastPayloadJSON,
	}, nil
}

func (f foundationCheckinStore) Save(ctx context.Context, rec checkin.Record) error {
	return f.store.SaveCheckinSettings(ctx, storage.CheckinState{
		Enabled:         rec.Enabled,
		InstallID:       rec.InstallID,
		LastSentAt:      rec.LastSentAt,
		LastStatus:      rec.LastStatus,
		LastPayloadJSON: rec.LastPayloadJSON,
	})
}

func newCheckinService(store *storage.Runtime, cfg appConfig, logger *slog.Logger) (*checkin.Service, error) {
	return checkin.New(checkin.Options{
		Store:      foundationCheckinStore{store: store.Foundation},
		Endpoint:   cfg.checkinURL,
		Version:    buildVersion(),
		Modules:    cfg.modules.Versions(),
		Arch:       runtime.GOARCH,
		OriginMode: checkin.ClassifyOriginMode(cfg.security.PublicURL),
		Now:        time.Now,
		Random:     rand.Reader,
		Logger:     logger,
		MaxJitter:  checkin.DefaultMaxJitter(),
	})
}
