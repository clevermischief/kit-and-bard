package services

import (
	"html"
	"regexp"
	"strings"
)

// maxDescription is the longest description kept, in characters: the longest a card takes.
const maxDescription = 4000

// The contract asks for plain text, but some library programs hand on a book's description
// as the HTML its publisher wrote. Only the tags such a description uses are looked for, so
// plain words with a < in them stay as they are.
var (
	descriptionTag  = regexp.MustCompile(`(?i)</?(?:a|b|blockquote|br|div|em|font|h[1-6]|hr|i|li|ol|p|small|span|strong|sub|sup|u|ul)(?:\s[^<>]*)?/?>`)
	descriptionItem = regexp.MustCompile(`(?i)<li(?:\s[^<>]*)?>|<br\s*/?>`)
	descriptionPart = regexp.MustCompile(`(?i)</?(?:blockquote|div|h[1-6]|hr|ol|p|ul)(?:\s[^<>]*)?/?>`)
	lineSpace       = regexp.MustCompile(`[ \t\x{00a0}]+`)
	aroundBreak     = regexp.MustCompile(` ?\n ?`)
	blankLines      = regexp.MustCompile(`\n{3,}`)
)

// descriptionFrom is a title's description as plain text, paragraphs a blank line apart.
func descriptionFrom(text string) string {
	if descriptionTag.MatchString(text) {
		text = strings.Join(strings.Fields(text), " ") // in HTML a line break in the source is a space
		text = descriptionItem.ReplaceAllString(text, "\n")
		text = descriptionPart.ReplaceAllString(text, "\n\n")
		text = html.UnescapeString(descriptionTag.ReplaceAllString(text, ""))
		text = lineSpace.ReplaceAllString(text, " ")
		text = aroundBreak.ReplaceAllString(text, "\n")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return clip(blankLines.ReplaceAllString(text, "\n\n"), maxDescription)
}
