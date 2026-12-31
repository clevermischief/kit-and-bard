package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"kitandbard/internal/instanceexport"
)

func TestReportsEachPlayerFromAnExport(t *testing.T) {
	records := []instanceexport.BatteryRecord{}
	history := []instanceexport.HistoryRecord{}
	unplugged := false
	for i := range 13 { // an hour of readings every five minutes, 6 points down
		level := int64(90 - i/2)
		at := int64(1800000000000 + i*300000)
		records = append(records, instanceexport.BatteryRecord{PlayerID: "p1", PlayerName: "Bedroom", At: at, Battery: &level, Charging: &unplugged, BatteryAt: at, ChargingAt: at})
	}
	history = append(history, instanceexport.HistoryRecord{PlayerID: "p1", StartedAt: 1800000000000, EndedAt: 1800003600000})
	raw, err := json.Marshal(map[string]any{"manifest": map[string]any{}, "sections": map[string]any{"players.battery": records, "players.history": history}})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(bytes.NewReader(raw), &out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "Bedroom") || !strings.Contains(text, "6.0 (") || !strings.Contains(text, "not yet") {
		t.Fatalf("report:\n%s", text)
	}
}

func TestRefusesAnExportWithoutBattery(t *testing.T) {
	err := run(strings.NewReader(`{"sections":{"players.history":[]}}`), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "Battery observations") {
		t.Fatalf("err = %v", err)
	}
}
