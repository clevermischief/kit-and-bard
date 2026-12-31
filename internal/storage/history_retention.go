package storage

import (
	"context"
	"encoding/json"

	"kitandbard/internal/history"
)

func (s *Store) HistoryRetention(ctx context.Context) (int, error) {
	raw, found, err := s.Setting(ctx, "history.retention_days")
	if err != nil || !found {
		return 0, err
	}
	var days int
	if json.Unmarshal(raw, &days) != nil || days < 1 || days > 3650 {
		return 0, history.ErrRetentionInvalid
	}
	return days, nil
}

func (s *Store) PutHistoryRetention(ctx context.Context, days int) error {
	if days < 0 || days > 3650 {
		return history.ErrRetentionInvalid
	}
	if days == 0 {
		return s.DeleteSetting(ctx, "history.retention_days")
	}
	raw, err := json.Marshal(days)
	if err != nil {
		return err
	}
	return s.PutSetting(ctx, "history.retention_days", raw)
}
