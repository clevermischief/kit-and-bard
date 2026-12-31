package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/history"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
)

func batteryFixture(t *testing.T, mode string) *accountFixture {
	t.Helper()
	f := testAccounts(t, mode, "http://example.com")
	logger := slog.New(slog.DiscardHandler)
	h, err := history.New(t.Context(), f.store, "history", logger, history.Options{Now: time.Now, RetentionStore: f.store})
	if err != nil {
		t.Fatal(err)
	}
	b, err := battery.New(t.Context(), battery.Options{Repository: f.store, Now: time.Now, HistoryDays: func() int { return h.Retention().Days }, Epoch: "battery", Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: logger, Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players,
		AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), HistorySettings: h, BatteryCollector: b, Battery: f.store.PlayerReports(f.store.LibraryReportMetadata())}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestBatterySettingsRoutesConfirmationRevisionAndValidation(t *testing.T) {
	f := batteryFixture(t, "none")
	w := f.request(t, "GET", "/api/v1/battery/settings", "")
	var c battery.BatteryConfig
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil || !c.Enabled || c.CardContext || c.RetentionDays != 365 {
		t.Fatal(w.Code, w.Body)
	}
	for _, body := range []string{`{}`, `{"config":{"revision":1,"retention_days":0}}`, `{"config":{"revision":1,"retention_days":1.5}}`, `{"config":{"revision":1,"retention_days":30},"extra":true}`} {
		if w := f.request(t, "PUT", "/api/v1/battery/settings", body); w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
	body := `{"config":{"revision":1,"enabled":true,"retention_days":30,"card_context":true},"confirm_shortening":false}`
	if w := f.request(t, "PUT", "/api/v1/battery/settings", body); w.Code != 409 {
		t.Fatal(w.Code)
	}
	body = strings.Replace(body, `"confirm_shortening":false`, `"confirm_shortening":true`, 1)
	if w := f.request(t, "PUT", "/api/v1/battery/settings", body); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/battery/settings", body); w.Code != 409 {
		t.Fatal("stale save", w.Code)
	}
	if f.calls.Load() != 0 {
		t.Fatal("settings contacted provider")
	}
}

func TestBatteryReportFiltersAndHidesPlayers(t *testing.T) {
	f := batteryFixture(t, "none")
	if err := f.store.SavePlayerSnapshots(t.Context(), []players.Record{{ID: "a", Name: "Visible", Model: "mini"}}); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UnixMilli() - 1000
	level := int64(0)
	if err := f.store.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{{PlayerID: "a", SessionID: "one", At: at, Battery: &level, BatteryAt: at, PolicyRevision: 1}}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api/v1/players/a/battery", "")
	var report battery.BatteryReport
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &report) != nil || len(report.Samples) != 1 || report.Samples[0].Battery == nil || *report.Samples[0].Battery != 0 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Body)
	}
	for _, query := range []string{"from=no", "from=-1", "from=2000&to=1000", "from=0"} {
		if w := f.request(t, "GET", "/api/v1/players/a/battery?"+query, ""); w.Code != 400 {
			t.Fatal(query, w.Code)
		}
	}
	if _, err := f.store.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Hidden: true}}}); err != nil {
		t.Fatal(err)
	}
	w = f.request(t, "GET", "/api/v1/players/a/battery", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"samples":[]`) {
		t.Fatal("hidden samples exposed", w.Code, w.Body)
	}
	if f.calls.Load() != 0 {
		t.Fatal("report contacted provider")
	}
}

// A phone clock a few seconds ahead of the server still gets the report, ending now.
func TestBatteryReportAcceptsClockAhead(t *testing.T) {
	f := batteryFixture(t, "none")
	if err := f.store.SavePlayerSnapshots(t.Context(), []players.Record{{ID: "a", Name: "Visible", Model: "mini"}}); err != nil {
		t.Fatal(err)
	}
	at, level := time.Now().UnixMilli()-1000, int64(40)
	if err := f.store.SaveBattery(t.Context(), battery.Batch{Samples: []battery.BatterySample{{PlayerID: "a", SessionID: "one", At: at, Battery: &level, BatteryAt: at, PolicyRevision: 1}}, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	ahead := time.Now().Add(5 * time.Second)
	query := fmt.Sprintf("from=%d&to=%d", ahead.Add(-36*time.Hour).UnixMilli(), ahead.UnixMilli())
	if w := f.request(t, "GET", "/api/v1/players/a/battery?"+query, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"samples":[{`) {
		t.Fatal(w.Code, w.Body)
	}
}

// A charging player gets a forecast to full from its own log; a hidden one gets nothing.
func TestBatteryForecastChargesToFullAndHidesPlayers(t *testing.T) {
	f := batteryFixture(t, "none")
	if err := f.store.SavePlayerSnapshots(t.Context(), []players.Record{{ID: "a", Name: "Visible", Model: "mini"}}); err != nil {
		t.Fatal(err)
	}
	start, on := time.Now().Add(-20*time.Minute).UnixMilli(), true
	var samples []battery.BatterySample
	for i := range int64(5) {
		at, level := start+i*5*60000, 40+i*5
		samples = append(samples, battery.BatterySample{PlayerID: "a", SessionID: "one", At: at, Battery: &level, Charging: &on, BatteryAt: at, ChargingAt: at, PolicyRevision: 1})
	}
	if err := f.store.SaveBattery(t.Context(), battery.Batch{Samples: samples, Cutoff: 1, ContextCutoff: 1}); err != nil {
		t.Fatal(err)
	}
	w := f.request(t, "GET", "/api/v1/players/a/battery/forecast", "")
	var outlook battery.Outlook
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &outlook) != nil || outlook.State != "charging" || outlook.Forecast == nil || outlook.Forecast.Target != 100 || outlook.Record.Validated {
		t.Fatal(w.Code, w.Body)
	}
	if _, err := f.store.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a", Hidden: true}}}); err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, "GET", "/api/v1/players/a/battery/forecast", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"none"`) {
		t.Fatal("hidden forecast exposed", w.Code, w.Body)
	}
}

func TestBatteryRoutesRetainAuthenticationOriginHostAndJSONGuards(t *testing.T) {
	f := batteryFixture(t, "admin")
	for _, route := range []struct{ method, path, body string }{{"GET", "/api/v1/battery/settings", ""}, {"PUT", "/api/v1/battery/settings", "{}"}, {"GET", "/api/v1/players/a/battery", ""}, {"GET", "/api/v1/players/a/battery/forecast", ""}} {
		if w := f.request(t, route.method, route.path, route.body); w.Code != 401 {
			t.Fatal(route, w.Code)
		}
	}
	f = batteryFixture(t, "none")
	for _, item := range []struct {
		host, origin, site, kind string
		status                   int
	}{
		{"malicious.test", "http://example.com", "same-origin", "application/json", 421},
		{"example.com", "http://malicious.test", "same-origin", "application/json", 403},
		{"example.com", "http://example.com", "cross-site", "application/json", 403},
		{"example.com", "http://example.com", "same-origin", "text/plain", 415},
	} {
		r := httptest.NewRequestWithContext(t.Context(), "PUT", "http://"+item.host+"/api/v1/battery/settings", strings.NewReader("{}"))
		r.Header.Set("Origin", item.origin)
		r.Header.Set("Sec-Fetch-Site", item.site)
		r.Header.Set("Content-Type", item.kind)
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != item.status {
			t.Fatal(item, w.Code)
		}
	}
}
