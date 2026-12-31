package yoto

// CardPresentation is bounded display metadata. Chapter order comes from the
// card's chapter list; opaque chapter keys must never be parsed as numbers.
type CardPresentation struct {
	CoverURL    string
	ChapterKeys []string
	// Icons maps {chapter, track} and {chapter, ""} key pairs to the public
	// 16x16 icon URL the card assigns; absent keys have no known icon.
	Icons map[[2]string]string
	// WebIcons marks keys whose item names a web-address icon; the address
	// itself stays in the saved card body.
	WebIcons map[[2]string]bool
	// Streams marks {chapter, track} keys of stream tracks.
	Streams map[[2]string]bool
	// Labels maps the same key pairs to the overlayLabel the player draws.
	Labels map[[2]string]string
}

// Icon is the track's icon, else its chapter's. How a v3 or mini shows icons
// for multi-track chapters is not verified, so this is a best guess.
func (p *CardPresentation) Icon(chapter, track string) string {
	icon, _ := p.IconSource(chapter, track)
	return icon
}

// IconSource is Icon with web icons: on each item a web icon wins over a pixel
// icon. web reports that the icon is a web icon,
// fetched through the dashboard; icon is then empty.
func (p *CardPresentation) IconSource(chapter, track string) (icon string, web bool) {
	if p == nil || chapter == "" {
		return "", false
	}
	if track != "" {
		key := [2]string{chapter, track}
		if p.WebIcons[key] {
			return "", true
		}
		if icon := p.Icons[key]; icon != "" {
			return icon, false
		}
	}
	key := [2]string{chapter, ""}
	if p.WebIcons[key] {
		return "", true
	}
	return p.Icons[key], false
}

// Stream reports whether the card marks this track as a stream.
func (p *CardPresentation) Stream(chapter, track string) bool {
	return p != nil && p.Streams[[2]string{chapter, track}]
}

// SafeArtworkURL accepts the same bounded public cover references as Library.
// The server cache applies its narrower host allowlist before fetching bytes.
func SafeArtworkURL(raw string) string { return SafeLibraryArtworkURL(raw) }
