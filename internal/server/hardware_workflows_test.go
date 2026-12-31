package server

import (
	"encoding/json"
	"kitandbard/internal/hardware"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHardwareCopyAndUndoRoutes(t *testing.T) {
	f, events, writes := hardwareFixture(t, "none")
	events.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: "p", Name: "Source"}, {ID: "q", Name: "Destination"}}})
	var view hardware.HardwareView
	w := f.request(t, "GET", "/api/v1/players/p/hardware", "")
	if json.Unmarshal(w.Body.Bytes(), &view) != nil {
		t.Fatal("read")
	}
	body := `{"revision":"` + view.Revision + `","action":"alarm_add","alarm":{"days":[true,false,false,false,false,false,false],"time":"07:00","sound":"4OD25","volume":2,"enabled":false}}`
	w = f.request(t, "PUT", "/api/v1/players/p/hardware", body)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil {
		t.Fatal("source setup")
	}
	w = f.request(t, "POST", "/api/v1/players/p/alarms/copy/preview", `{"revision":"`+view.Revision+`","indices":[0],"target_id":"q"}`)
	var plan hardware.HardwareCopyPreview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &plan) != nil || *writes != 1 {
		t.Fatal("preview mutated")
	}
	w = f.request(t, "POST", "/api/v1/players/p/alarms/copy/apply", `{"target_id":"q","token":"`+plan.Token+`"}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || *writes != 2 {
		t.Fatal("copy apply failed")
	}
	checkRouteUndo(t, f, view, writes)
}

func TestHardwareWorkflowsHaveAuthOriginAndVisibilityGuards(t *testing.T) {
	paths := []string{"/api/v1/players/p/alarms/copy/preview", "/api/v1/players/p/alarms/copy/apply", "/api/v1/players/p/hardware/undo/preview", "/api/v1/players/p/hardware/undo/apply"}
	f, _, _ := hardwareFixture(t, "admin")
	for _, path := range paths {
		if w := f.request(t, "POST", path, `{}`); w.Code != 401 {
			t.Fatal("workflow auth bypass")
		}
	}
	f, events, _ := hardwareFixture(t, "none")
	for _, path := range paths {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://example.com"+path, strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://attacker.test")
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("workflow origin bypass")
		}
	}
	events.Replace(PlayerList{Status: "ready", Players: []PlayerView{}})
	for _, path := range paths {
		if w := f.request(t, "POST", path, `{}`); w.Code != 404 {
			t.Fatal("hidden workflow exposed")
		}
	}
}

func checkRouteUndo(t *testing.T, f *accountFixture, view hardware.HardwareView, writes *int) {
	t.Helper()
	w := f.request(t, "POST", "/api/v1/players/q/hardware/undo/preview", `{"revision":"`+view.Revision+`"}`)
	var undo hardware.HardwareUndoPreview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &undo) != nil || *writes != 2 {
		t.Fatal("undo preview failed")
	}
	w = f.request(t, "POST", "/api/v1/players/q/hardware/undo/apply", `{"token":"`+undo.Token+`"}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Alarms) != 0 || *writes != 3 {
		t.Fatal("undo failed")
	}
}
