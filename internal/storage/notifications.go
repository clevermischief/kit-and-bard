package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"kitandbard/internal/notify"
	"kitandbard/internal/storage/playersdb"
)

// Notification channels belong to Players. The sealed secret is stored as given;
// this layer never opens it.

func notifyChannel(row playersdb.NotifyChannel) (notify.Stored, error) {
	var events []string
	if err := json.Unmarshal([]byte(row.Events), &events); err != nil {
		return notify.Stored{}, errors.New("invalid notification channel events")
	}
	return notify.Stored{Channel: notify.Channel{ID: row.ID, Kind: row.Kind, Name: row.Name, Enabled: row.Enabled == 1, Events: events,
		Host: row.Host, Revision: row.Revision, LastStatus: row.LastStatus, LastAt: row.LastAt}, Sealed: row.Secret}, nil
}

func (s *Store) NotifyChannels(ctx context.Context) ([]notify.Stored, error) {
	rows, err := playersdb.New(s.tenant.read).NotifyChannels(ctx)
	if err != nil {
		return nil, err
	}
	channels := make([]notify.Stored, 0, len(rows))
	for _, row := range rows {
		channel, err := notifyChannel(row)
		if err != nil {
			return nil, err
		}
		channels = append(channels, channel)
	}
	return channels, nil
}

func (s *Store) NotifyChannel(ctx context.Context, id int64) (notify.Stored, error) {
	row, err := playersdb.New(s.tenant.read).NotifyChannel(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return notify.Stored{}, notify.ErrNotFound
	}
	if err != nil {
		return notify.Stored{}, err
	}
	return notifyChannel(row)
}

func (s *Store) CreateNotifyChannel(ctx context.Context, channel notify.Stored) (int64, error) {
	events, err := json.Marshal(channel.Events)
	if err != nil {
		return 0, err
	}
	return playersdb.New(s.tenant.write).CreateNotifyChannel(ctx, playersdb.CreateNotifyChannelParams{
		Kind: channel.Kind, Name: channel.Name, Enabled: boolInt(channel.Enabled), Events: string(events), Host: channel.Host, Secret: channel.Sealed,
	})
}

func (s *Store) UpdateNotifyChannel(ctx context.Context, channel notify.Stored) error {
	events, err := json.Marshal(channel.Events)
	if err != nil {
		return err
	}
	count, err := playersdb.New(s.tenant.write).UpdateNotifyChannel(ctx, playersdb.UpdateNotifyChannelParams{
		Name: channel.Name, Enabled: boolInt(channel.Enabled), Events: string(events), Host: channel.Host, Secret: channel.Sealed,
		ID: channel.ID, Revision: channel.Revision,
	})
	if err != nil || count == 1 {
		return err
	}
	if _, err := s.NotifyChannel(ctx, channel.ID); err != nil {
		return err
	}
	return notify.ErrConflict
}

func (s *Store) DeleteNotifyChannel(ctx context.Context, id int64) error {
	count, err := playersdb.New(s.tenant.write).DeleteNotifyChannel(ctx, id)
	if err == nil && count == 0 {
		return notify.ErrNotFound
	}
	return err
}

func (s *Store) RecordNotifyDelivery(ctx context.Context, id int64, status string, at int64) error {
	return playersdb.New(s.tenant.write).RecordNotifyDelivery(ctx, playersdb.RecordNotifyDeliveryParams{LastStatus: status, LastAt: at, ID: id})
}
