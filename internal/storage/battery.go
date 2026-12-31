package storage

import (
	"context"

	"kitandbard/internal/battery"
	"kitandbard/internal/storage/playersdb"
)

func batteryConfig(row playersdb.BatterySetting) battery.BatteryConfig {
	return battery.BatteryConfig{Revision: row.Revision, Enabled: row.Enabled == 1, RetentionDays: int(row.RetentionDays), CardContext: row.CardContext == 1}
}

func (s *Store) BatteryConfig(ctx context.Context) (battery.BatteryConfig, error) {
	row, err := playersdb.New(s.tenant.read).BatteryConfig(ctx)
	return batteryConfig(row), err
}

func (s *Store) PutBatteryConfig(ctx context.Context, save battery.PolicySave) (battery.BatteryConfig, error) {
	change := save.Change
	if err := change.Config.Validate(); err != nil {
		return battery.BatteryConfig{}, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return battery.BatteryConfig{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	row, err := q.BatteryConfig(ctx)
	if err != nil {
		return battery.BatteryConfig{}, err
	}
	if row.Revision != change.Config.Revision {
		return battery.BatteryConfig{}, battery.ErrConflict
	}
	if int64(change.Config.RetentionDays) < row.RetentionDays && !change.ConfirmShortening {
		return battery.BatteryConfig{}, battery.ErrConfirmation
	}
	count, err := q.PutBatteryConfig(ctx, playersdb.PutBatteryConfigParams{Enabled: boolInt(change.Config.Enabled), RetentionDays: int64(change.Config.RetentionDays), CardContext: boolInt(change.Config.CardContext), Revision: change.Config.Revision})
	if err != nil {
		return battery.BatteryConfig{}, err
	}
	if count != 1 {
		return battery.BatteryConfig{}, battery.ErrConflict
	}
	if err := pruneBattery(ctx, q, save.Cutoff, save.ContextCutoff); err != nil {
		return battery.BatteryConfig{}, err
	}
	if err := tx.Commit(); err != nil {
		return battery.BatteryConfig{}, err
	}
	config := change.Config
	config.Revision++
	return config, nil
}

func (s *Store) SaveBattery(ctx context.Context, batch battery.Batch) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	for _, sample := range batch.Samples {
		if err := saveBatterySample(ctx, q, sample, batch); err != nil {
			return err
		}
	}
	if batch.Prune {
		if err := pruneBattery(ctx, q, batch.Cutoff, batch.ContextCutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func saveBatterySample(ctx context.Context, q *playersdb.Queries, sample battery.BatterySample, batch battery.Batch) error {
	params := withConditions(playersdb.SaveBatterySampleParams{PlayerID: sample.PlayerID, SessionID: sample.SessionID, At: sample.At,
		Battery: nullableInt(sample.Battery), Charging: nullableBool(sample.Charging), Volume: nullableInt(sample.Volume),
		BatteryAt: sample.BatteryAt, ChargingAt: sample.ChargingAt, VolumeAt: sample.VolumeAt, PolicyRevision: sample.PolicyRevision, Cutoff: batch.Cutoff}, sample.Conditions)
	if err := q.SaveBatterySample(ctx, params); err != nil {
		return err
	}
	if sample.CardID == "" {
		return nil
	}
	return q.SaveBatteryContext(ctx, playersdb.SaveBatteryContextParams{PlayerID: sample.PlayerID, SessionID: sample.SessionID, At: sample.At,
		CardID: sample.CardID, Playback: sample.Playback, CardAt: sample.CardAt, PlaybackAt: sample.PlaybackAt,
		PolicyRevision: sample.PolicyRevision, RecordingRevision: sample.RecordingRevision, ContextCutoff: batch.ContextCutoff})
}

func pruneBattery(ctx context.Context, q *playersdb.Queries, cutoff, contextCutoff int64) error {
	if err := q.PruneBattery(ctx, cutoff); err != nil {
		return err
	}
	return q.PruneBatteryContext(ctx, contextCutoff)
}
