package studio

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"kitandbard/internal/builder"
)

// MaxNumeral is the highest number Yoto's own icon set draws.
const MaxNumeral = 30

var numeralTitle = regexp.MustCompile(`^Numbers? - (\d{1,2})$`)

// Numerals are Yoto's numeral icons, "yoto:#…" for 1 to MaxNumeral at index n-1, "" for a
// number the catalogue does not have (such as 20). A chapter with no icon of
// its own shows its number; nothing is uploaded to the account for it.
func (s *Service) Numerals(ctx context.Context) ([]string, error) {
	catalog, err := s.opts.Store.IconCatalog(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, MaxNumeral)
	for _, c := range catalog {
		m := numeralTitle.FindStringSubmatch(c.Title)
		if c.Source != CatalogYoto || m == nil {
			continue
		}
		if n, _ := strconv.Atoi(m[1]); n >= 1 && n <= MaxNumeral && out[n-1] == "" {
			out[n-1] = "yoto:#" + c.MediaID
		}
	}
	return out, nil
}

// withNumerals gives each chapter with neither icon nor web icon a numeral: the number its
// label names, or the number of its place on the card, counted from 1, when it has no label.
// A label that is not a number gets none, so the player draws the label. The
// items are copied; the draft keeps no icon.
func withNumerals(items []builder.Item, numerals []string) []builder.Item {
	out := make([]builder.Item, len(items))
	for i, it := range items {
		if it.Icon == "" && it.WebIcon == "" {
			if n, ok := numeralFor(it.Label, i+1); ok && n <= len(numerals) {
				it.Icon = numerals[n-1]
			}
		}
		out[i] = it
	}
	return out
}

// numeralFor is the number whose picture a chapter with no icon of its own shows: its
// label's when the label is a number of one or two digits, and its place when it has no
// label. The browser decides the same way (web/src/lib/chapter-labels.ts).
func numeralFor(label string, place int) (int, bool) {
	label = strings.TrimSpace(label)
	if label == "" {
		return place, true
	}
	if len(label) > 2 {
		return 0, false
	}
	n := 0
	for _, r := range label {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, n >= 1
}

// numbered is withNumerals with the catalogue's numerals.
func (s *Service) numbered(ctx context.Context, items []builder.Item) ([]builder.Item, error) {
	numerals, err := s.Numerals(ctx)
	if err != nil {
		return nil, err
	}
	return withNumerals(items, numerals), nil
}
