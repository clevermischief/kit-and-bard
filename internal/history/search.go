package history

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// SearchEntries mirrors Library's accent-insensitive substring and single-edit
// word matching. All terms must match one play's combined titles.
func SearchEntries(entries []Entry, query string) []Entry {
	terms := strings.Fields(normalizeSearch(query))
	if len(terms) == 0 {
		return entries
	}
	matched := make([]Entry, 0)
	for _, entry := range entries {
		if matchesTitles(entry, terms) {
			matched = append(matched, entry)
		}
	}
	return matched
}

func normalizeSearch(value string) string {
	var out strings.Builder
	for _, r := range norm.NFD.String(value) {
		switch {
		case unicode.Is(unicode.M, r):
			continue
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			out.WriteRune(unicode.ToLower(r))
		default:
			out.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

func matchesTitles(entry Entry, terms []string) bool {
	text := normalizeSearch(entry.CardTitle + " " + entry.ChapterTitle + " " + entry.TrackTitle)
	words := strings.Fields(text)
	for _, term := range terms {
		if !matchesTerm(text, words, term) {
			return false
		}
	}
	return true
}

func matchesTerm(text string, words []string, term string) bool {
	if strings.Contains(text, term) {
		return true
	}
	for _, word := range words {
		if closeWord([]rune(term), []rune(word)) {
			return true
		}
	}
	return false
}

func closeWord(a, b []rune) bool {
	if len(a) < 4 || len(a)-len(b) > 1 || len(b)-len(a) > 1 {
		return false
	}
	i, j, changes := 0, 0, 0
	for i < len(a) && j < len(b) {
		if a[i] == b[j] {
			i++
			j++
			continue
		}
		changes++
		if changes > 1 {
			return false
		}
		switch {
		case transposed(a[i:], b[j:]):
			i += 2
			j += 2
		case len(a) > len(b):
			i++
		case len(b) > len(a):
			j++
		default:
			i++
			j++
		}
	}
	if i < len(a) || j < len(b) {
		changes++
	}
	return changes <= 1
}

func transposed(a, b []rune) bool {
	return len(a) > 1 && len(b) > 1 && a[0] == b[1] && a[1] == b[0]
}
