package yoto

import (
	"net/http"
	"testing"
)

func TestArtworkRejectsUnsafeAndCredentialBearingURLs(t *testing.T) {
	for _, raw := range []string{"http://card-content.yotoplay.com/a", "https://evil.test/a", "https://yotoplay.com.evil.test/a",
		"https://user:secret@card-content.yotoplay.com/a", "https://card-content.yotoplay.com/a?token=secret",
		"https://card-content.yotoplay.com/a#secret", "https://card-content.yotoplay.com:444/a", "data:image/svg+xml,test"} {
		if SafeArtworkURL(raw) != "" {
			t.Fatal("unsafe artwork URL accepted")
		}
	}
	if SafeArtworkURL("https://card-content.yotoplay.com/a.jpg") == "" {
		t.Fatal("safe artwork rejected")
	}
}

func TestCardPresentationKeepsCoverAndOrderedOpaqueChapters(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
		return answer(200, `{"card":{"title":"Story","metadata":{"cover":{"imageL":"https://evil.test/private","imageM":"https://card-content.yotoplay.com/cover.jpg"}},"content":{"chapters":[{"key":"opaque-z","tracks":[{"audioUrl":"private"}]},{"key":"opaque-a"}]}}}`), nil
	}))
	metadata, err := managedAPI(t, c, "one").CardTitle(t.Context(), "fake-access", "CardA")
	if err != nil {
		t.Fatal(err)
	}
	p := metadata.Presentation
	if p == nil || p.CoverURL != "https://card-content.yotoplay.com/cover.jpg" || len(p.ChapterKeys) != 2 || p.ChapterKeys[1] != "opaque-a" {
		t.Fatal("presentation did not preserve safe artwork and chapter order")
	}
}
