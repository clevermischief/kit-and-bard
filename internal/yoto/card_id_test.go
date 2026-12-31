package yoto

import (
	"encoding/json"
	"os"
	"testing"
)

func TestProviderCardIDContract(t *testing.T) {
	raw, err := os.ReadFile("testdata/provider-card-ids.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct{ Valid, Invalid []string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, id := range cases.Valid {
		if !ValidCardID(id) {
			t.Errorf("rejected %q", id)
		}
	}
	for _, id := range cases.Invalid {
		if ValidCardID(id) {
			t.Errorf("accepted %q", id)
		}
	}
}
