package yoto

import "testing"

func TestLibraryArtworkAllowsOnlyPublicImagesAndBoundedResize(t *testing.T) {
	for _, raw := range []string{"https://card-content.yotoplay.com/art?width=400", "https://cdn.yoto.io/art?width=800", "https://card-content.yotoplay.com/art"} {
		if SafeLibraryArtworkURL(raw) != raw {
			t.Fatal("valid public image rejected")
		}
	}
	for _, raw := range []string{"http://cdn.yoto.io/art", "https://cdn.yoto.io.evil.test/art", "https://evil.test/art", "https://user:secret@cdn.yoto.io/art", "https://cdn.yoto.io/art?token=private", "https://cdn.yoto.io/art?width=400&token=private", "https://cdn.yoto.io/art?width=0", "https://cdn.yoto.io/art?width=4001", "https://cdn.yoto.io/art?width=%2B400", "https://cdn.yoto.io/art?width=400&width=200", "https://cdn.yoto.io/art?", "https://cdn.yoto.io/art#private"} {
		if SafeLibraryArtworkURL(raw) != "" {
			t.Fatal("unsafe public image accepted")
		}
	}
}
