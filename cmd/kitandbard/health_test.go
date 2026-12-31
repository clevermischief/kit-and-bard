package main

import (
	"testing"

	"kitandbard/internal/server"
)

func TestFleetCountsBrokerSessions(t *testing.T) {
	fleet := fleetOf(server.PlayerList{Status: "ready", Players: []server.PlayerView{
		{ID: "a", MQTTSession: "connected"}, {ID: "b", MQTTSession: "disconnected"}, {ID: "c"}}})
	if !fleet.Ready || fleet.Players != 3 || fleet.Connected != 1 {
		t.Fatalf("fleet %+v", fleet)
	}
	if fleetOf(server.PlayerList{Status: "needs_sign_in"}).Ready {
		t.Fatal("unready fleet reported ready")
	}
	if grantState(t.Context(), nil) != "" {
		t.Fatal("a disabled module reported a grant")
	}
}
