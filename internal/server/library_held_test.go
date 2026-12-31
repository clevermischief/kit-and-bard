package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

const (
	heldTitle = "Invented surprise"
	heldRoute = "/api/v1/library/quarantine/cards"
)

type heldLibrary struct {
	testLibrary
	err error
}

func (*heldLibrary) SetQuarantine(context.Context, bool) error             { return nil }
func (*heldLibrary) ReleaseGifts(context.Context, []library.GiftRef) error { return nil }
func (*heldLibrary) HoldGifts(context.Context, []library.GiftRef) error    { return nil }
func (*heldLibrary) GiftTitle(context.Context, library.GiftRef) (string, error) {
	return heldTitle, nil
}
func (l *heldLibrary) HeldCards(context.Context) ([]yoto.LibraryCard, error) {
	if l.err != nil {
		return nil, l.err
	}
	return []yoto.LibraryCard{{ID: "Held", Title: heldTitle, Kind: "official", CoverURL: "/api/v1/artwork/" + strings.Repeat("e", 64) + "/tile1"}}, nil
}

func heldFixture(t *testing.T) (*accountFixture, *heldLibrary) {
	t.Helper()
	f := testAccounts(t, "none", "http://example.com")
	source := &heldLibrary{}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players,
		AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: strings.NewReader("unused"), Library: source,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return f, source
}

func linkAccount(t *testing.T, f *accountFixture) {
	t.Helper()
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
}

// The card scanner asks for the embargoed cards. A linked account gets them
// from the protected route, uncached; the ordinary library stays masked.
func TestScannerGetsEmbargoedCards(t *testing.T) {
	f, _ := heldFixture(t)
	linkAccount(t, f)
	w := f.request(t, "POST", heldRoute, "{}")
	var view QuarantinedCards
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Cards) != 1 || view.Cards[0].Title != heldTitle {
		t.Fatal("the scanner did not get the embargoed card", w.Code, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("embargoed cards may be cached")
	}
	if w := f.request(t, "GET", "/api/v1/library", ""); w.Code != 200 || strings.Contains(w.Body.String(), heldTitle) {
		t.Fatal("the ordinary library showed an embargoed card", w.Body)
	}
}

func TestEmbargoedCardsNeedALinkedAccountAndAProtectedRequest(t *testing.T) {
	f, source := heldFixture(t)
	if w := f.request(t, "POST", heldRoute, "{}"); w.Code != 200 || strings.Contains(w.Body.String(), heldTitle) {
		t.Fatal("an unlinked account was shown embargoed cards", w.Code, w.Body)
	}
	linkAccount(t, f)
	if w := f.request(t, "GET", heldRoute, ""); w.Code == 200 {
		t.Fatal("embargoed cards were readable with a plain GET")
	}
	if w := f.request(t, "POST", heldRoute, `{"unknown":1}`); w.Code != 400 {
		t.Fatal("an invalid request was served", w.Code)
	}
	source.err = library.ErrAccountChanged
	if w := f.request(t, "POST", heldRoute, "{}"); w.Code != 409 || strings.Contains(w.Body.String(), heldTitle) {
		t.Fatal("a changed account still got embargoed cards", w.Code)
	}
}
