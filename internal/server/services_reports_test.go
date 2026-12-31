package server

import (
	"context"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/listenreport"
	"kitandbard/internal/modules"
)

// reportsFake keeps one connection's listening-report settings.
type reportsFake struct{ saved listenreport.Settings }

func (r *reportsFake) For(_ context.Context, id int64) (listenreport.Settings, error) {
	if r.saved.Connection == id {
		return r.saved, nil
	}
	return listenreport.Settings{Connection: id, Who: map[int64]string{}}, nil
}

func (r *reportsFake) Save(_ context.Context, s listenreport.Settings) error {
	if !s.Valid() {
		return listenreport.ErrInvalid
	}
	r.saved = s
	return nil
}

func TestServiceReportSettingsRoutes(t *testing.T) {
	reports := &reportsFake{}
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) {
			o.Modules, o.Services, o.Reports, o.StudioVault, o.Artwork = modules.Both, &servicesFake{}, reports, o.Vault, fakeArtwork{}
		})
	view := answered[ServiceReportsView](t, f, "GET", "/api/v1/services/1/reports", "")
	sameAnswer(t, "off until turned on", view, ServiceReportsView{Settings: ServiceReportSettings{Who: []ServiceReportMatch{}},
		Listeners: []ServiceListener{{ID: "listener-1", Label: "Sam"}, {ID: "listener-2", Label: "Alex"}}})
	body := `{"enabled":true,"who":[{"profile":4,"listener":"listener-2"},{"profile":2,"listener":"listener-1"}],"default_listener":"","offline":true}`
	saved := answered[ServiceReportSettings](t, f, "PUT", "/api/v1/services/1/reports", body)
	sameAnswer(t, "saved", saved, ServiceReportSettings{Enabled: true, Who: []ServiceReportMatch{{2, "listener-1"}, {4, "listener-2"}}, Offline: true})
	for _, bad := range []string{`{"enabled":true,"who":[{"profile":4,"listener":"a b"}],"default_listener":"","offline":false}`,
		`{"enabled":true,"who":[{"profile":4,"listener":"x"},{"profile":4,"listener":"y"}],"default_listener":"","offline":false}`} {
		if w := f.request(t, "PUT", "/api/v1/services/1/reports", bad); w.Code != 400 {
			t.Fatal(bad, w.Code, w.Body)
		}
	}
}
