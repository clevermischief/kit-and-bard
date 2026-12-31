package yoto

import "testing"

func TestDefaultCoversAreTheVerifiedSet(t *testing.T) {
	covers := DefaultCovers()
	if len(covers) != 176 {
		t.Fatalf("got %d covers, want 176", len(covers))
	}
	seen := map[string]bool{}
	for _, c := range covers {
		if seen[c.Name] || DefaultCoverURL(c.Name) != c.URL || DefaultCoverName(c.URL) != c.Name {
			t.Fatalf("cover %+v does not round-trip", c)
		}
		if got, stock := CoverSource(c.URL); got != c.URL || !stock {
			t.Fatalf("CoverSource(%q) = %q, %v", c.URL, got, stock)
		}
		seen[c.Name] = true
	}
	if covers[0].Name != "apple_blue" || covers[175].Name != "unicorn_yellow" {
		t.Fatalf("order: first %q, last %q", covers[0].Name, covers[175].Name)
	}
}

func TestCoverChoicesMayLeaveAHalfToChance(t *testing.T) {
	last := func(n int) int { return n - 1 }
	for choice, want := range map[string]string{
		"star_green": "star_green", "random_green": "unicorn_green", "star_random": "star_yellow", "random_random": "unicorn_yellow",
		"": "", "random": "", "dog_random": "", "random_purple": "", "random_random_x": "",
	} {
		if got := ResolveCover(choice, last); got != want {
			t.Fatalf("ResolveCover(%q) = %q, want %q", choice, got, want)
		}
		if ValidCoverChoice(choice) != (want != "") {
			t.Fatalf("ValidCoverChoice(%q)", choice)
		}
	}
}

func TestDefaultCoverNamesRejectEverythingElse(t *testing.T) {
	for _, name := range []string{"", "star", "star_", "_green", "star_purple", "dog_blue", "star_green.gif", "../star_green", "STAR_GREEN"} {
		if DefaultCoverURL(name) != "" {
			t.Fatalf("DefaultCoverURL(%q) accepted", name)
		}
	}
	for raw, want := range map[string]string{
		"https://cdn.yoto.io/myo-cover/bee_green.gif":           "bee_green",
		"https://cdn.yoto.io/myo-cover/bee_green.gif?width=250": "bee_green",
		"https://cdn.yoto.io/myo-cover/bee_purple.gif":          "",
		"http://cdn.yoto.io/myo-cover/bee_green.gif":            "",
		"https://cdn.yoto.io/myo-cover/bee_green.png":           "",
		"https://card-content.yotoplay.com/x/pub/abc":           "",
	} {
		if got := DefaultCoverName(raw); got != want {
			t.Fatalf("DefaultCoverName(%q) = %q, want %q", raw, got, want)
		}
	}
}
