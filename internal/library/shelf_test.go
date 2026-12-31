package library

import (
	"encoding/json"
	"kitandbard/internal/yoto"
	"os"
	"slices"
	"testing"
)

func TestShelfOrder(t *testing.T) {
	raw, err := os.ReadFile("testdata/shelf.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cards []yoto.LibraryCard
		Order []string
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if got := ShelfIDs(f.Cards); !slices.Equal(got, f.Order) {
		t.Fatal(got, f.Order)
	}
}
