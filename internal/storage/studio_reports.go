package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"kitandbard/internal/listenreport"
	"kitandbard/internal/services"
	"kitandbard/internal/storage/studiodb"
)

// Listening reports in the Studio store, beside the connections they go to.

func (s *Store) ReportSettings(ctx context.Context) ([]listenreport.Settings, error) {
	rows, err := studiodb.New(s.tenant.read).ReportSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]listenreport.Settings, 0, len(rows))
	for _, row := range rows {
		who := map[int64]string{}
		if err := json.Unmarshal([]byte(row.Who), &who); err != nil {
			return nil, errors.New("invalid listening report settings")
		}
		out = append(out, listenreport.Settings{Connection: row.ConnectionID, Enabled: row.Enabled == 1, Who: who, Default: row.DefaultListener, Offline: row.Offline == 1})
	}
	return out, nil
}

// SaveReportSettings keeps one connection's settings; a connection that is gone answers
// services.ErrNotFound.
func (s *Store) SaveReportSettings(ctx context.Context, set listenreport.Settings, now time.Time) error {
	who, err := json.Marshal(set.Who)
	if err != nil {
		return err
	}
	if _, err := s.ConnectedService(ctx, set.Connection); err != nil {
		return err
	}
	return studiodb.New(s.tenant.write).SaveReportSettings(ctx, studiodb.SaveReportSettingsParams{ConnectionID: set.Connection, Enabled: boolInt(set.Enabled),
		Who: string(who), DefaultListener: set.Default, Offline: boolInt(set.Offline), UpdatedAt: now.UnixMilli()})
}

// QueueReports adds reports to send, in one transaction. A report already queued keeps its
// place: its id is the same.
func (s *Store) QueueReports(ctx context.Context, reports []listenreport.Queued, now time.Time) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	for _, r := range reports {
		body, err := json.Marshal(r.Report)
		if err != nil {
			return err
		}
		if err := q.QueueListeningReport(ctx, studiodb.QueueListeningReportParams{ID: r.Report.ID, ConnectionID: r.Connection, ItemID: r.Item,
			Body: string(body), CreatedAt: now.UnixMilli(), NextAt: now.UnixMilli()}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DueReports(ctx context.Context, now time.Time, limit int) ([]listenreport.Queued, error) {
	rows, err := studiodb.New(s.tenant.read).DueListeningReports(ctx, studiodb.DueListeningReportsParams{NextAt: now.UnixMilli(), Limit: int64(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]listenreport.Queued, 0, len(rows))
	for _, row := range rows {
		var report services.ListeningReport
		if err := json.Unmarshal([]byte(row.Body), &report); err != nil {
			return nil, errors.New("invalid queued listening report")
		}
		out = append(out, listenreport.Queued{Connection: row.ConnectionID, Item: row.ItemID, Report: report, Created: time.UnixMilli(row.CreatedAt)})
	}
	return out, nil
}

func (s *Store) DelayReport(ctx context.Context, id string, next time.Time) error {
	return studiodb.New(s.tenant.write).DelayListeningReport(ctx, studiodb.DelayListeningReportParams{NextAt: next.UnixMilli(), ID: id})
}

func (s *Store) DeleteReport(ctx context.Context, id string) error {
	return studiodb.New(s.tenant.write).DeleteListeningReport(ctx, id)
}

func (s *Store) PruneReports(ctx context.Context, before time.Time) error {
	_, err := studiodb.New(s.tenant.write).PruneListeningReports(ctx, before.UnixMilli())
	return err
}
