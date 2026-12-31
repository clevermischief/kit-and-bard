package icons

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestShrinkMatchesTheBrowser reads the cases the web tests write, so Go's GIF conversion
// gives exactly the pixels the browser does for a still picture.
func TestShrinkMatchesTheBrowser(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/pixel-resample.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Cases []struct {
			Name          string
			Width, Height int
			Data, Want    []int
			Fit           string
			Square        *Square
			Side          int
		}
	}
	if err := json.Unmarshal(raw, &golden); err != nil || len(golden.Cases) == 0 {
		t.Fatal("golden cases", err)
	}
	bytesOf := func(v []int) []byte {
		out := make([]byte, len(v))
		for i, x := range v {
			out[i] = byte(x)
		}
		return out
	}
	for _, c := range golden.Cases {
		got, err := Shrink(bytesOf(c.Data), c.Width, c.Height, Fit{Mode: c.Fit, Square: c.Square}, c.Side)
		if err != nil || !slices.Equal(got, bytesOf(c.Want)) {
			t.Errorf("%s: %v\n got %v\nwant %v", c.Name, err, got, c.Want)
		}
	}
	if _, err := Shrink(make([]byte, 4), 1, 1, Fit{Mode: "zoom"}, 16); err == nil {
		t.Fatal("unknown fit accepted")
	}
}
