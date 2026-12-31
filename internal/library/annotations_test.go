package library

import (
	"strings"
	"testing"
)

func TestAnnotationValidationMatchesBrowserTextLimits(t *testing.T) {
	for _, notes := range []string{"", "line one\nline two\tend", strings.Repeat("x", 4000), strings.Repeat("\U0001f319", 2000)} {
		if !ValidAnnotation(Annotation{Visibility: "library", CardID: "A", Notes: notes}) {
			t.Fatal("valid notes rejected")
		}
	}
	for _, notes := range []string{strings.Repeat("x", 4001), strings.Repeat("\U0001f319", 2001), "bad\x00", "bad\u0085", string([]byte{0xff})} {
		if ValidAnnotation(Annotation{Visibility: "library", CardID: "A", Notes: notes}) {
			t.Fatal("invalid notes accepted")
		}
	}
}
