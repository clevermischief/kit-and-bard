package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/listening"
	"kitandbard/internal/modules"
)

func listeningFixture(t *testing.T, mode string) *accountFixture {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	now := func() time.Time { return time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC) }
	service, err := listening.New(t.Context(), listening.Options{Store: f.store, Now: now, Logger: slog.New(slog.DiscardHandler),
		Chapters: func(context.Context, []string) (map[string][]listening.Chapter, error) { return nil, nil },
		Titles:   func(context.Context, []string) (map[string]string, error) { return nil, nil },
		Zone:     func() *time.Location { return time.UTC }, HistoryDays: func() int { return 365 }})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: now, Random: strings.NewReader("unused"), Listening: service}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestListeningReportPeriods(t *testing.T) {
	f := listeningFixture(t, "none")
	w := f.request(t, "GET", "/api/v1/listening/report", "")
	var report listening.ListeningReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || report.First != "2026-11-30" || report.Last != "2026-12-06" || len(report.Days) != 7 {
		t.Fatal(w.Code, w.Body)
	}
	if report.Played == nil || report.Players == nil || report.Repeats == nil || report.Calendar == nil || len(report.Hours) != 24 {
		t.Fatal("lists must not be null", w.Body)
	}
	for query, want := range map[string]int{
		"first_day=2026-01-01&last_day=2026-12-31&kind=year":     200,
		"first_day=2026-12-07&last_day=2026-12-08":               400, // has not begun
		"first_day=2026-12-06&last_day=2026-12-01":               400,
		"first_day=2026-12-06":                                   400,
		"first_day=2000-01-01&last_day=2026-12-06":               400,
		"first_day=x&last_day=y":                                 400,
		"first_day=2026-12-01&last_day=2026-12-06&listener=zero": 400,
		"first_day=2026-12-01&last_day=2026-12-06&listener=1":    400, // no profiles here
	} {
		if w := f.request(t, "GET", "/api/v1/listening/report?"+query, ""); w.Code != want {
			t.Fatal(query, w.Code, w.Body)
		}
	}
}

func TestListeningSettingsAPI(t *testing.T) {
	f := listeningFixture(t, "none")
	for _, step := range []struct {
		body string
		want int
	}{
		{`{"totals_days":400,"expected_days":1095,"confirm_shortening":false,"kind":"","cards":[]}`, 409},
		{`{"totals_days":400,"expected_days":1095,"confirm_shortening":true,"kind":"","cards":[]}`, 200},
		{`{"totals_days":500,"expected_days":1095,"confirm_shortening":false,"kind":"","cards":[]}`, 409},
		{`{"totals_days":3651,"expected_days":400,"confirm_shortening":false,"kind":"","cards":[]}`, 400},
		{`{"totals_days":0,"expected_days":0,"confirm_shortening":false,"kind":"week","cards":["when","summary"]}`, 200},
		{`{"totals_days":0,"expected_days":0,"confirm_shortening":false,"kind":"week","cards":["when","when"]}`, 400},
		{`{"totals_days":0,"expected_days":0,"confirm_shortening":false,"kind":"day","cards":[]}`, 400},
		{`{"cards":["unknown"],"kind":"year"}`, 400},
	} {
		if w := f.request(t, "PUT", "/api/v1/listening/settings", step.body); w.Code != step.want {
			t.Fatal(step.body, w.Code, w.Body)
		}
	}
	var view listening.ListeningSettingsView
	w := f.request(t, "GET", "/api/v1/listening/settings", "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Settings.TotalsDays != 400 || strings.Join(view.Settings.Week, ",") != "when,summary" || view.HistoryDays != 365 {
		t.Fatal(w.Code, w.Body)
	}
}

func TestReviewVideoWithoutConfiguredWorker(t *testing.T) {
	f := listeningFixture(t, "none")
	probe := f.request(t, "GET", "/api/v1/listening/video?shape=story", "")
	if probe.Code != 200 || strings.TrimSpace(probe.Body.String()) != `{"widths":[]}` {
		t.Fatal(probe.Code, probe.Body)
	}
	if w := f.request(t, "POST", "/api/v1/listening/video", "{}"); w.Code != 503 {
		t.Fatal(w.Code)
	}
}

func TestListeningNeedsAnAdministrator(t *testing.T) {
	f := listeningFixture(t, "admin")
	for _, path := range []string{"/api/v1/listening/report", "/api/v1/listening/settings", "/api/v1/listening/video?shape=story"} {
		if w := f.request(t, "GET", path, ""); w.Code != 401 {
			t.Fatal(path, w.Code)
		}
	}
}
