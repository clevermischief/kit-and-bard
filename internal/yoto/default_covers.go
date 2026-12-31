package yoto

import (
	"slices"
	"strings"
)

// Yoto's ready-made MYO covers: a picture in a colour, each a GIF at
// https://cdn.yoto.io/myo-cover/<picture>_<colour>.gif. Yoto publishes no list; this one comes
// from a community tool and all 176 names answered 200 image/gif, while
// names outside it answer 403. Only the names are kept here; the pictures stay Yoto's.

// DefaultCoverBase is where the ready-made covers live.
const DefaultCoverBase = "https://cdn.yoto.io/myo-cover/"

func defaultCoverPictures() []string {
	return []string{"apple", "bee", "book", "cactus", "cat-keytar", "cherries", "cloud", "diamond", "drum", "fish", "flower",
		"ghost", "ice-cream", "lolly", "microphone", "radio", "rocket", "skull", "star", "strawberry", "sun", "unicorn"}
}

func defaultCoverColours() []string {
	return []string{"blue", "grapefruit", "green", "lilac", "mint", "orange", "red", "yellow"}
}

// DefaultCover is one ready-made cover.
type DefaultCover struct {
	Name    string `json:"name"` // "<picture>_<colour>"
	Picture string `json:"picture"`
	Colour  string `json:"colour"`
	URL     string `json:"url"`
}

// DefaultCovers lists every ready-made cover, picture by picture.
func DefaultCovers() []DefaultCover {
	pictures, colours := defaultCoverPictures(), defaultCoverColours()
	out := make([]DefaultCover, 0, len(pictures)*len(colours))
	for _, p := range pictures {
		for _, c := range colours {
			name := p + "_" + c
			out = append(out, DefaultCover{Name: name, Picture: p, Colour: c, URL: DefaultCoverBase + name + ".gif"})
		}
	}
	return out
}

// DefaultCoverURL is the address of the named ready-made cover, or "" if there is none.
func DefaultCoverURL(name string) string {
	p, c, ok := strings.Cut(name, "_")
	if !ok || !slices.Contains(defaultCoverPictures(), p) || !slices.Contains(defaultCoverColours(), c) {
		return ""
	}
	return DefaultCoverBase + name + ".gif"
}

// DefaultCoverName is the name of the ready-made cover at raw, or "" if raw is not one. A
// width query (which that server ignores) is allowed.
func DefaultCoverName(raw string) string {
	rest, ok := strings.CutPrefix(raw, DefaultCoverBase)
	if !ok {
		return ""
	}
	rest, _, _ = strings.Cut(rest, "?")
	name, ok := strings.CutSuffix(rest, ".gif")
	if !ok || DefaultCoverURL(name) == "" {
		return ""
	}
	return name
}

// RandomCoverPart stands for "any" in a cover choice: "random_green" is a random picture in
// green, "star_random" a star in a random colour, "random_random" anything.
const RandomCoverPart = "random"

// ValidCoverChoice reports whether choice is a ready-made cover's name, with either half
// allowed to be RandomCoverPart.
func ValidCoverChoice(choice string) bool {
	p, c, ok := strings.Cut(choice, "_")
	return ok && (p == RandomCoverPart || slices.Contains(defaultCoverPictures(), p)) &&
		(c == RandomCoverPart || slices.Contains(defaultCoverColours(), c))
}

// ResolveCover turns a valid choice into one cover's name, filling each random half with
// random(n), a number in [0, n). It returns "" for an invalid choice.
func ResolveCover(choice string, random func(n int) int) string {
	if !ValidCoverChoice(choice) {
		return ""
	}
	p, c, _ := strings.Cut(choice, "_")
	if p == RandomCoverPart {
		pictures := defaultCoverPictures()
		p = pictures[random(len(pictures))]
	}
	if c == RandomCoverPart {
		colours := defaultCoverColours()
		c = colours[random(len(colours))]
	}
	return p + "_" + c
}

// NoCoverURL is what the Yoto app shows for a Make Your Own card with no cover saved: the
// ready-made yellow unicorn. The dashboard shows the same, for display only; nothing
// is written to the card.
const NoCoverURL = DefaultCoverBase + "unicorn_yellow.gif"
