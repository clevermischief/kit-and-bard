package builder

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTitleFromFilename(t *testing.T) {
	for name, want := range map[string]string{
		"03 - The_Gruffalo.m4a":           "The Gruffalo",
		"3. Room on the Broom.mp3":        "Room on the Broom",
		"01) Chapter One.mp3":             "Chapter One",
		"07_The__Snail_and_the_Whale.mp3": "The Snail and the Whale",
		"012-Zog.mp3":                     "Zog",
		"1984.mp3":                        "1984",
		"1984 - Chapter 1.mp3":            "1984 - Chapter 1",
		"01.mp3":                          "",
		"007":                             "",
		"Track 01.mp3":                    "Track 01",
		`C:\Music\Book\02 - Part Two.m4b`: "Part Two",
		"folder/04 – Été.mp3":             "Été",
		"  05 -   Spaced   Out  .mp3":     "Spaced Out",
		"no-extension":                    "no-extension",
		".hidden":                         ".hidden",
		"05 -.mp3":                        "05 -",
	} {
		if got := TitleFromFilename(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestTitleFromFilenameKeepsWholeCharacters(t *testing.T) {
	got := TitleFromFilename(strings.Repeat("é", TitleMax+10) + ".mp3")
	if utf8.RuneCountInString(got) != TitleMax || !utf8.ValidString(got) {
		t.Fatalf("%d characters, valid %v", utf8.RuneCountInString(got), utf8.ValidString(got))
	}
}
