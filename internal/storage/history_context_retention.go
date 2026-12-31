package storage

import (
	"context"
	"encoding/json"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/storage/playersdb"
)

// ApplyHistoryRetention expires dependent listening context in the same commit
// as the policy. A rapid shorten/increase cannot bring expired context back.
func (s *Store) ApplyHistoryRetention(ctx context.Context, override, effective int, now time.Time) error {
	if override < 0 || override > 3650 || effective < 1 || effective > 3650 {
		return history.ErrRetentionInvalid
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	if override == 0 {
		err = q.DeleteSetting(ctx, playersdb.DeleteSettingParams{TenantID: "default", Key: "history.retention_days"})
	} else {
		raw, encodeErr := json.Marshal(override)
		if encodeErr != nil {
			return encodeErr
		}
		err = q.PutSetting(ctx, playersdb.PutSettingParams{TenantID: "default", Key: "history.retention_days", Value: string(raw)})
	}
	if err != nil {
		return err
	}
	cutoff := now.Add(-time.Duration(effective) * 24 * time.Hour).UnixMilli()
	if err := q.PruneHistoryPlaySends(ctx, cutoff); err != nil {
		return err
	}
	// The command log is kept as long as History.
	if err := q.PruneCommands(ctx, cutoff); err != nil {
		return err
	}
	if err := q.PruneBatteryContext(ctx, cutoff); err != nil {
		return err
	}
	return tx.Commit()
}
