package builder

import "testing"

func TestKeptCoverNames(t *testing.T) {
	t.Parallel()
	if id, ok := KeptCoverID(KeptCover(12)); !ok || id != 12 {
		t.Fatal(id, ok)
	}
	for _, bad := range []string{"", "kept:", "kept:0", "kept:-1", "kept:012", "kept:+3", "kept:1x", "star_green", "Kept:1"} {
		if _, ok := KeptCoverID(bad); ok {
			t.Errorf("%q named a kept cover", bad)
		}
	}
	for cover, want := range map[string]bool{"kept:4": true, "star_random": true, "kept:x": false, "dog_blue": false} {
		if validCover(cover) != want {
			t.Errorf("%q: want %v", cover, want)
		}
	}
}

func TestTitleCoversNameOnlyThisServersPictures(t *testing.T) {
	t.Parallel()
	good := TitleCover{Title: "Book", Image: "/api/v1/services/7/items/item-17/cover"}
	if !validTitleCovers(nil) || !validTitleCovers([]TitleCover{good}) {
		t.Fatal("refused a title's cover")
	}
	for _, image := range []string{"", "https://elsewhere/x.png", "//elsewhere/api/v1/services/7/items/a/cover", "/api/v1/services/7/items/../../x/cover", "/api/v1/services/7/items/a/cover?x"} {
		if validTitleCovers([]TitleCover{{Image: image}}) {
			t.Errorf("accepted %q", image)
		}
	}
	if validTitleCovers(make([]TitleCover, MaxTitleCovers+1)) {
		t.Error("accepted too many")
	}
}
