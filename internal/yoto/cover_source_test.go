package yoto

import "testing"

func TestCoverSourceAsksForTheDashboardWidth(t *testing.T) {
	cases := []struct {
		raw, want string
		stock     bool
	}{
		{"https://card-content.yotoplay.com/yoto/pub/abc?width=250", "https://card-content.yotoplay.com/yoto/pub/abc?width=360", false},
		{"https://card-content.yotoplay.com/1erM5mPGhIcT~/pub/abc", "https://card-content.yotoplay.com/1erM5mPGhIcT~/pub/abc?width=360", false},
		{"https://cdn.yoto.io/myo-cover/bee_green.gif?width=250", "https://cdn.yoto.io/myo-cover/bee_green.gif", true},
		{"https://cdn.yoto.io/myo-cover/unicorn_orange.gif", "https://cdn.yoto.io/myo-cover/unicorn_orange.gif", true},
		{"https://cdn.yoto.io/other/picture.png", "https://cdn.yoto.io/other/picture.png", false},
		{"https://media-secure-v2.api.yotoplay.com/icons/abcdefgh", "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh", false},
		{"https://example.com/cover.png", "https://example.com/cover.png", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, stock := CoverSource(c.raw)
		if got != c.want || stock != c.stock {
			t.Fatalf("CoverSource(%q) = %q, %v; want %q, %v", c.raw, got, stock, c.want, c.stock)
		}
		if got != "" && got != c.raw && SafeLibraryArtworkURL(got) != got {
			t.Fatalf("rewritten address %q is not one the cache accepts", got)
		}
	}
}
