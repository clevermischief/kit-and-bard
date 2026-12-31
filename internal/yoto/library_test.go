package yoto

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestLibraryProjectsProviderDatesWithoutLeakingPrivateMetadata(t *testing.T) {
	body := `{"cards":[{"cardId":"CardA","addedAt":"2026-01-02T00:00:00Z","createdAt":"2020-01-01T00:00:00Z","updatedAt":"2025-01-01T00:00:00Z","lastPlayedAt":"2026-10-25T22:00:00-02:00","card":{"cardId":"CardA","title":"  Forest  ","userId":"yoto","updatedAt":"2026-10-20T12:30:00Z","creatorEmail":"private@example.test","shareLinkUrl":"private-share","metadata":{"author":"René","cover":{"imageL":"https://card-content.yotoplay.com/art?private=x","imageM":"https://card-content.yotoplay.com/art"},"media":{"duration":120}},"content":{"audioUrl":"private-audio"}}}]}`
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/card/family/library" || req.Header.Get("Authorization") != "Bearer fake-access" {
			t.Error("incorrect library read")
		}
		return answer(200, body), nil
	}))
	cards, err := managedAPI(t, c, "one").Library(t.Context(), "fake-access")
	if err != nil || len(cards) != 1 {
		t.Fatal("library read failed", err)
	}
	card := cards[0]
	if card.FamilyEntryCreatedAt == nil || *card.FamilyEntryCreatedAt != 1577836800000 {
		t.Fatal("lost the older family-entry creation date")
	}
	if card.Title != "Forest" || card.Kind != "official" || card.CoverURL != "https://card-content.yotoplay.com/art" || *card.AddedAt != 1767312000000 || *card.PlayedAt != 1792972800000 || *card.ChangedAt != 1792499400000 {
		t.Fatal("metadata/date projection incorrect", card)
	}
	raw, err := json.Marshal(card)
	if err != nil || strings.Contains(string(raw), "private") {
		t.Fatal("private upstream metadata leaked")
	}
}

func TestLibraryUnknownDatesAndEmptyCollections(t *testing.T) {
	for _, body := range []string{`{"cards":[]}`, `{"cards":[{"cardId":"CardA","addedAt":"not-a-date","card":{"title":"Story","createdAt":"2020-01-01T00:00:00Z"}}]}`} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, body), nil }))
		cards, err := managedAPI(t, c, "one").Library(t.Context(), "fake-access")
		if err != nil {
			t.Fatal(err)
		}
		if len(cards) > 0 && (cards[0].AddedAt != nil || cards[0].PlayedAt != nil || cards[0].ChangedAt != nil) {
			t.Fatal("invented a provider date")
		}
	}
}

func TestLibraryRejectsMalformedSnapshotRatherThanClearingCache(t *testing.T) {
	for _, body := range []string{`{}`, `{"cards":null}`, `{"cards":[{"cardId":"../bad","card":{"title":"Fine"}}]}`, `{"cards":[{"cardId":"A","card":{"title":" "}}]}`, `{"cards":[{"cardId":"A","card":{"cardId":"B","title":"Fine"}}]}`, `{"cards":[{"cardId":"A","card":{"title":"Fine"}},{"cardId":"A","card":{"title":"Duplicate"}}]}`} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, body), nil }))
		if _, err := managedAPI(t, c, "one").Library(t.Context(), "fake-access"); err == nil {
			t.Fatal("accepted invalid snapshot")
		}
	}
}

func TestLibraryShowsTheYellowUnicornForAMyoCardWithoutCover(t *testing.T) {
	body := `{"cards":[{"cardId":"CardA","shareType":"myo","card":{"cardId":"CardA","title":"Mine","metadata":{"cover":{}}}},` +
		`{"cardId":"CardB","card":{"cardId":"CardB","title":"Official","userId":"yoto","metadata":{}}}]}`
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, body), nil }))
	cards, err := managedAPI(t, c, "one").Library(t.Context(), "fake-access")
	if err != nil || len(cards) != 2 {
		t.Fatal(err)
	}
	if cards[0].Kind != "myo" || cards[0].CoverURL != NoCoverURL || cards[1].CoverURL != "" {
		t.Fatalf("%+v", cards)
	}
	if source, stock := CoverSource(cards[0].CoverURL); source != NoCoverURL || !stock {
		t.Fatal("the stand-in cover is not served as a ready-made cover")
	}
}
