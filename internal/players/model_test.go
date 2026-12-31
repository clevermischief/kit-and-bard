package players

import (
	"strings"
	"testing"
)

func TestAliasBoundaries(t *testing.T) {
	current := Collection{Revision: 7, Players: []Record{{ID: "a", Active: true}}}
	for _, alias := range []string{"", "  Reading shelf  ", strings.Repeat("界", 80)} {
		change, err := ValidateChange(current, Change{Revision: 7, Players: []Preference{{ID: "a", Alias: alias}}})
		if err != nil || change.Players[0].Alias != strings.TrimSpace(alias) {
			t.Fatal("valid alias rejected")
		}
	}
	for _, alias := range []string{strings.Repeat("x", 81), "line\nbreak", "null\x00byte", string([]byte{0xff})} {
		if _, err := ValidateChange(current, Change{Revision: 7, Players: []Preference{{ID: "a", Alias: alias}}}); err != ErrInvalid {
			t.Fatal("invalid alias accepted")
		}
	}
}
