package storage

import (
	"testing"
	"time"

	"kitandbard/internal/listenreport"
	"kitandbard/internal/modules"
	"kitandbard/internal/services"
)

// Listening report settings and their queue live with the connection and go with it.
func TestListeningReportSettingsAndQueue(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	id, err := s.CreateConnectedService(ctx, serviceRow("Shelf"))
	if err != nil {
		t.Fatal(err)
	}
	settings := listenreport.Settings{Connection: id, Enabled: true, Who: map[int64]string{3: "listener-1"}, Default: "", Offline: true}
	if err := s.SaveReportSettings(ctx, settings, now); err != nil {
		t.Fatal(err)
	}
	all, err := s.ReportSettings(ctx)
	same(t, "settings", err, all, []listenreport.Settings{settings})
	if err := s.SaveReportSettings(ctx, listenreport.Settings{Connection: 99, Who: map[int64]string{}}, now); err != services.ErrNotFound {
		t.Fatal("settings for a connection that is gone", err)
	}
	report := services.ListeningReport{ID: "kb-1", Listener: "listener-1", Started: now.UTC(), Ended: now.Add(time.Minute).UTC(), To: 60, Heard: 60, FinishedParts: []int{2}}
	q := listenreport.Queued{Connection: id, Item: "item-17", Report: report}
	if err := s.QueueReports(ctx, []listenreport.Queued{q, q}, now); err != nil {
		t.Fatal(err)
	}
	q.Created = now
	due, err := s.DueReports(ctx, now, 10)
	same(t, "due", err, due, []listenreport.Queued{q})
	if err := s.DelayReport(ctx, "kb-1", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if due, err := s.DueReports(ctx, now, 10); err != nil || len(due) != 0 {
		t.Fatal("a delayed report is due", due, err)
	}
	if err := s.PruneReports(ctx, now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if due, err := s.DueReports(ctx, now.Add(2*time.Hour), 10); err != nil || len(due) != 0 {
		t.Fatal("a report past its time is kept", due, err)
	}
	if err := s.DeleteConnectedService(ctx, id); err != nil {
		t.Fatal(err)
	}
	if all, err := s.ReportSettings(ctx); err != nil || len(all) != 0 {
		t.Fatal("settings outlive their connection", all, err)
	}
}
