package yoto

import "testing"

func TestUploadedCoverURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://card-content.yotoplay.com/1erM5mabc":      true,
		"http://card-content.yotoplay.com/1erM5mabc":       false,
		"https://card-content.yotoplay.com/":               false,
		"https://evil.example/card-content.yotoplay.com/x": false,
		"https://user@card-content.yotoplay.com/x":         false,
		"star_green": false,
	} {
		if (UploadedCoverURL(raw) != "") != ok {
			t.Errorf("%q: want %t", raw, ok)
		}
	}
	if !ValidDraftCover("star_random") || !ValidDraftCover("https://card-content.yotoplay.com/x1") || ValidDraftCover("https://cdn.yoto.io/x") {
		t.Error("ValidDraftCover")
	}
	if CoverImageURL("https://card-content.yotoplay.com/x1") != "https://card-content.yotoplay.com/x1" || CoverImageURL("star_green") != DefaultCoverBase+"star_green.gif" {
		t.Error("CoverImageURL")
	}
}
