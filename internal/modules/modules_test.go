package modules

import "testing"

func TestParse(t *testing.T) {
	for raw, want := range map[string]Selection{"": Both, "players": Players, "studio": Studio, "players,studio": Both, " studio, players ": Both} {
		got, err := Parse(raw)
		if err != nil || got != want {
			t.Fatal(raw, got, err)
		}
	}
	for _, raw := range []string{" ", ",", "players,", "players,players", "studio,studio", "unknown", "Players"} {
		if _, err := Parse(raw); err == nil {
			t.Fatal("invalid modules accepted", raw)
		}
	}
	if Selection(8).Valid() || !Selection(0).Players() || !Selection(0).Studio() {
		t.Fatal("invalid/default constructor selection")
	}
}
