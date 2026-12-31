package storage

import (
	"context"
	"database/sql"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/storage/playersdb"
)

// BatteryReport pins policy, visibility and retained context in Players before
// reading library titles. Enrichment cannot add samples or revive hidden context.
func (r *PlayerReports) BatteryReport(ctx context.Context, f battery.Filter) (battery.BatteryReport, error) {
	report, err := r.batterySnapshot(ctx, f)
	if err != nil {
		return battery.BatteryReport{}, err
	}
	ids := make([]string, 0, len(report.Samples))
	for _, sample := range report.Samples {
		ids = append(ids, sample.CardID)
	}
	titles, err := r.reportTitles(ctx, ids)
	if err != nil {
		return battery.BatteryReport{}, err
	}
	for i := range report.Samples {
		sample := &report.Samples[i]
		if title, found := titles[sample.CardID]; sample.CardID != "" && found {
			sample.CardTitle = title
		}
	}
	report.Summary = battery.Summarize(report.Samples, f.From, f.To)
	if err := ctx.Err(); err != nil {
		return battery.BatteryReport{}, err
	}
	return report, nil
}

func (r *PlayerReports) batterySnapshot(ctx context.Context, f battery.Filter) (battery.BatteryReport, error) {
	tx, err := r.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return battery.BatteryReport{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	row, err := q.ReportBatteryConfig(ctx)
	if err != nil {
		return battery.BatteryReport{}, err
	}
	config := battery.BatteryConfig{Revision: row.Revision, Enabled: row.Enabled == 1, RetentionDays: int(row.RetentionDays), CardContext: row.CardContext == 1}
	from := max(f.From, f.Now-int64(config.RetentionDays)*24*time.Hour.Milliseconds())
	rows, err := q.BatteryReportRows(ctx, playersdb.BatteryReportRowsParams{PlayerID: f.PlayerID, FromTime: from, ToTime: f.To, ContextCutoff: f.HistoryCutoff})
	if err != nil {
		return battery.BatteryReport{}, err
	}
	if len(rows) > battery.ReportLimit {
		return battery.BatteryReport{}, battery.ErrTooLarge
	}
	report := battery.BatteryReport{Config: config, From: f.From, To: f.To, Samples: make([]battery.BatterySample, 0, len(rows))}
	for _, row := range rows {
		report.Samples = append(report.Samples, battery.BatterySample{PlayerID: row.PlayerID, SessionID: row.SessionID, At: row.At,
			Battery: optionalInt(row.Battery), Charging: optionalBool(row.Charging), Volume: optionalInt(row.Volume),
			BatteryAt: row.BatteryAt, ChargingAt: row.ChargingAt, VolumeAt: row.VolumeAt, CardID: row.CardID, CardTitle: row.CardTitle,
			Playback: row.Playback, CardAt: row.CardAt, PlaybackAt: row.PlaybackAt, Conditions: rowConditions(row)})
	}
	return report, tx.Commit()
}
