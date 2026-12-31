package yoto

import (
	"net/url"
	"strconv"
	"strings"
)

// CoverWidth is the width the dashboard asks for when it shows a cover: a phone
// draws a library tile about 120 points wide at three pixels per point.
const CoverWidth = 360

// CoverSource is the address the dashboard fetches to show a cover, and whether the cover
// is one of Yoto's default MYO covers. Yoto's card image server resizes to any
// width (always as PNG), so a card cover is asked for at CoverWidth. A default MYO cover
// (cdn.yoto.io/myo-cover/<name>.gif) is the same file on every card that uses it and that
// server ignores a width, so it is named without one. Anything else comes back as given.
func CoverSource(raw string) (string, bool) {
	if SafeLibraryArtworkURL(raw) == "" {
		return raw, false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw, false
	}
	switch strings.ToLower(u.Hostname()) {
	case "card-content.yotoplay.com":
		u.RawQuery = "width=" + strconv.Itoa(CoverWidth)
		return u.String(), false
	case "cdn.yoto.io":
		if strings.HasPrefix(u.Path, "/myo-cover/") {
			u.RawQuery = ""
			return u.String(), true
		}
	}
	return raw, false
}
