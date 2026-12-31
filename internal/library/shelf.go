package library

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"kitandbard/internal/yoto"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

const seriesNumber = `(?:\b(?:book|season|series|volume|vol\.?|part|episode|number|no\.)\s*|#\s*)(\d{1,4})`

var (
	bracketSeries = regexp.MustCompile(`(?i)^(.*?)\s*\(([^()]*?)\s*` + seriesNumber + `\)\s*$`)
	inlineSeries  = regexp.MustCompile(`(?i)^(.*?)[\s,:–—-]*` + seriesNumber + `\b[\s:.,–—-]*(.*)$`)
	article       = regexp.MustCompile(`(?i)^(?:the|an|a)\s+`)
)

func shelfTitle(title string) string {
	// Remove marks before compatibility decomposition (™ would decompose to TM).
	title = strings.Map(func(r rune) rune {
		if strings.ContainsRune("®™©", r) {
			return -1
		}
		return r
	}, title)
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.M, r) {
			return -1
		}
		return r
	}, norm.NFKD.String(title))
	plain = strings.TrimLeftFunc(plain, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	if bare := article.ReplaceAllString(plain, ""); strings.TrimSpace(bare) != "" {
		plain = bare
	}
	return strings.Join(strings.FieldsFunc(plain, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("-‐‑–—_:/", r) }), " ")
}

func shelfKey(card yoto.LibraryCard) string {
	var name, number, rest string
	if m := bracketSeries.FindStringSubmatch(card.Title); m != nil {
		name, number, rest = m[2], m[3], m[1]
	} else if m := inlineSeries.FindStringSubmatch(card.Title); m != nil {
		name, number, rest = m[1], m[2], m[3]
	}
	name = shelfTitle(name)
	if name == "" {
		name = shelfTitle(card.Series)
	}
	if number == "" || name == "" {
		return shelfTitle(card.Title)
	}
	return strings.TrimSpace(name + " " + number + " " + shelfTitle(rest))
}

// ShelfIDs files the visible cards by title and numbered series.
func ShelfIDs(cards []yoto.LibraryCard) []string {
	type item struct{ id, title, key string }
	rows := make([]item, len(cards))
	for i, c := range cards {
		rows[i] = item{c.ID, c.Title, shelfKey(c)}
	}
	words := collate.New(language.English, collate.Loose, collate.Numeric)
	slices.SortFunc(rows, func(a, b item) int {
		if n := words.CompareString(a.key, b.key); n != 0 {
			return n
		}
		if n := words.CompareString(a.title, b.title); n != 0 {
			return n
		}
		return cmp.Compare(a.id, b.id)
	})
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.id
	}
	return ids
}

// ShelfPositions returns one-based ranks scoped to this consumer's visible cards.
func ShelfPositions(cards []yoto.LibraryCard) map[string]int {
	positions := make(map[string]int, len(cards))
	for i, id := range ShelfIDs(cards) {
		positions[id] = i + 1
	}
	return positions
}
