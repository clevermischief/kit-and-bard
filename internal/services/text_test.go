package services

import (
	"strings"
	"testing"
)

func TestDescriptionFrom(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ in, want string }{
		"plain text stays":             {"A boat.\n\nFor ages < 5 & up, I <3 it.", "A boat.\n\nFor ages < 5 & up, I <3 it."},
		"windows line ends":            {"One.\r\n\r\nTwo.", "One.\n\nTwo."},
		"paragraphs and marks":         {"<p>A <b>boat</b> &amp; a\nlantern.</p><p class=\"x\">The&nbsp;end.</p>", "A boat & a lantern.\n\nThe end."},
		"line breaks":                  {"One<br>Two<br />Three<BR/><br/><br/><br/>Four", "One\nTwo\nThree\n\nFour"},
		"list":                         {"<div>Has:<ul><li>a fox</li><li>a bear</li></ul></div>", "Has:\n\na fox\na bear"},
		"an escaped tag is only words": {"<p>Write &lt;b&gt; here</p>", "Write <b> here"},
		"tags and nothing else":        {"<p> </p><br>", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := descriptionFrom(tc.in); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := len([]rune(descriptionFrom(strings.Repeat("é", 5000)))); got != maxDescription {
		t.Fatalf("a long description kept %d characters", got)
	}
}
