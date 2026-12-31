package builder

import (
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TitleFromFilename makes a track title from a file name.
// "03 - The_Gruffalo.m4a" gives "The Gruffalo". Only a number of up to three digits
// followed by a separator is dropped, so "1984.mp3" keeps its title. A name that is only
// such a number gives "", and the page asks for a title instead.
func TitleFromFilename(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	if ext := path.Ext(name); ext != "" && ext != name {
		name = strings.TrimSuffix(name, ext)
	}
	if rest, ok := dropTrackNumber(strings.TrimSpace(name)); ok {
		name = rest
	}
	name = strings.Join(strings.Fields(strings.ReplaceAll(name, "_", " ")), " ")
	if isShortNumber(name) {
		return ""
	}
	return truncate(name, TitleMax)
}

// dropTrackNumber removes a leading "03 - ", "3. ", "03) ", "03_" or "03-" when a title follows.
func dropTrackNumber(name string) (string, bool) {
	digits := 0
	for digits < len(name) && digits < 4 && name[digits] >= '0' && name[digits] <= '9' {
		digits++
	}
	if digits == 0 || digits > 3 {
		return name, false
	}
	rest := strings.TrimLeft(name[digits:], " ")
	r, size := utf8.DecodeRuneInString(rest)
	if !strings.ContainsRune("-–.)_", r) {
		return name, false
	}
	rest = strings.TrimSpace(rest[size:])
	if rest == "" {
		return name, false
	}
	return rest, true
}

func isShortNumber(s string) bool {
	if s == "" || len(s) > 3 {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// truncate keeps at most n characters, never splitting one.
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
