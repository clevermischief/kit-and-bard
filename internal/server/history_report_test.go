package server

import (
	"encoding/csv"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
)

func TestHistorySummaryAndCSVShareFiltersAndGuardrails(t *testing.T) {
	f := testAccounts(t, "none", "http://example.com")
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), History: f.store.PlayerReports(f.store.LibraryReportMetadata())}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.SavePlayerSnapshots(t.Context(), []players.Record{{ID: "a", Name: "=1+2", Active: true}}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveHistory(t.Context(), []history.Entry{{ID: "play", PlayerID: "a", CardID: "CardA", ChapterTitle: "A, \"quoted\"\nchapter", StartedAt: 1000, EndedAt: 5000, Source: "yoto_inferred"}}, 0); err != nil {
		t.Fatal(err)
	}
	query := "?from=1970-01-01T00:00:02Z&to=1970-01-01T00:00:06Z&timezone=Europe%2FBerlin&player=a"
	w := f.request(t, "GET", "/api/v1/history/summary"+query, "")
	var summary history.Summary
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &summary) != nil || summary.Milliseconds != 3000 {
		t.Fatal(w.Code, w.Body)
	}
	w = f.request(t, "GET", "/api/v1/history/export.csv"+query, "")
	assertHistoryCSV(t, w)
	assertAssumedHistoryController(t, f, query)
	assertHistorySearchReports(t, f, query)
	assertHistoryReportGuards(t, f)
}

func assertAssumedHistoryController(t *testing.T, f *accountFixture, query string) {
	t.Helper()
	var page history.Page
	w := f.request(t, "GET", "/api/v1/history"+query, "")
	requireFixtureOK(t, json.Unmarshal(w.Body.Bytes(), &page))
	if len(page.Entries) != 1 || page.Entries[0].Source != "player_assumed" {
		t.Fatal(page)
	}
	var activity history.ActivityDays
	w = f.request(t, "GET", "/api/v1/history/sessions"+query, "")
	requireFixtureOK(t, json.Unmarshal(w.Body.Bytes(), &activity))
	if len(activity.Sessions) != 1 || activity.Sessions[0].Session.Source != "player_assumed" ||
		len(activity.Sessions[0].Session.Entries) != 1 || activity.Sessions[0].Session.Entries[0].Source != "player_assumed" {
		t.Fatal(activity)
	}
}

func assertHistorySearchReports(t *testing.T, f *accountFixture, query string) {
	t.Helper()
	for _, term := range []string{"qutoed", "unrelated"} {
		filtered := query + "&search=" + term
		w := f.request(t, "GET", "/api/v1/history"+filtered, "")
		var page history.Page
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatal(w.Code, w.Body)
		}
		want, ms := 1, int64(3000)
		if term == "unrelated" {
			want, ms = 0, 0
		}
		if len(page.Entries) != want {
			t.Fatal(page)
		}
		w = f.request(t, "GET", "/api/v1/history/summary"+filtered, "")
		var summary history.Summary
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &summary) != nil || summary.Milliseconds != ms {
			t.Fatal(w.Code, w.Body)
		}
		w = f.request(t, "GET", "/api/v1/history/export.csv"+filtered, "")
		rows, err := csv.NewReader(w.Body).ReadAll()
		if w.Code != 200 || err != nil || len(rows) != want+1 {
			t.Fatal(w.Code, rows, err)
		}
	}
}

func assertHistoryCSV(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	rows, err := csv.NewReader(w.Body).ReadAll()
	if w.Code != 200 || err != nil || len(rows) != 2 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(w.Code, rows, err)
	}
	if rows[0][0] != "player_id" || rows[1][1] != "'=1+2" || rows[1][5] != "A, \"quoted\"\nchapter" || rows[1][10] != "3000" || rows[1][11] != "player_assumed" {
		t.Fatal(rows)
	}
}

func assertHistoryReportGuards(t *testing.T, f *accountFixture) {
	t.Helper()
	for _, path := range []string{"summary", "export.csv"} {
		for _, invalid := range []string{"?timezone=Invalid", "?timezone=Local", "?cursor=1000:x", "?from=1970-01-01T00:00:00Z&to=2026-01-01T00:00:00Z"} {
			if w := f.request(t, "GET", "/api/v1/history/"+path+invalid, ""); w.Code != 400 {
				t.Fatal(path, invalid, w.Code)
			}
		}
		admin := testAccounts(t, "admin", "http://example.com")
		if w := admin.request(t, "GET", "/api/v1/history/"+path, ""); w.Code != 401 {
			t.Fatal(path, w.Code)
		}
	}
}
