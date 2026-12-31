package builder

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"kitandbard/internal/yoto"
)

// Problem codes. The web app shows each in the parent's language.
const (
	CodeTitleMissing         = "title_missing"
	CodeTitleTooLong         = "title_too_long"
	CodeNoItems              = "no_items"
	CodeItemTitleMissing     = "item_title_missing"
	CodeItemTitleTooLong     = "item_title_too_long"
	CodeItemSourceMissing    = "item_source_missing" // neither or both of audio and stream
	CodeAudioPending         = "audio_pending"       // still uploading or transcoding
	CodeIconInvalid          = "icon_invalid"
	CodeWebIconInvalid       = "web_icon_invalid"
	CodeAudioRefInvalid      = "audio_ref_invalid"
	CodeAudioFormatMissing   = "audio_format_missing"
	CodeTrackTooLong         = "track_too_long"
	CodeStreamURLInvalid     = "stream_url_invalid"
	CodeLabelTooLong         = "label_too_long"
	CodeLabelInvalid         = "label_invalid"
	CodeDescriptionTooLong   = "description_too_long"
	CodeCardFull             = "card_full"               // an edited card stays one card
	CodeCoverUnknown         = "cover_unknown"           // not a ready-made cover's name or an uploaded cover
	CodeSourceAndTracks      = "source_and_tracks"       // a new chapter with both its own source and Tracks
	CodeChapterTooManyTracks = "chapter_too_many_tracks" // one chapter over a card's track limit
)

// DescriptionMax is the longest card description, in characters.
const DescriptionMax = 4000

// LabelMax is the longest chapter label, in characters. The number of characters
// a player displays may differ.
const LabelMax = 12

const maxStreamURL = 2048

// Icon and audio references are opaque Yoto identifiers; these bound them so a draft
// cannot carry anything else into a card body.
var (
	iconRef    = regexp.MustCompile(`^yoto:#[A-Za-z0-9_-]{1,128}$`)
	formatName = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
)

// ValidIconRef reports whether ref is a static icon reference a card may carry:
// "yoto:#<mediaId>".
func ValidIconRef(ref string) bool { return iconRef.MatchString(ref) }

// Validate lists every problem in a draft. It does not check the number of items or the
// card's total length: Plan spreads a long draft over several cards.
func Validate(d Draft, lim Limits) Problems {
	var p Problems
	title := strings.TrimSpace(d.Title)
	switch {
	case title == "":
		p = append(p, Problem{Code: CodeTitleMissing})
	case utf8.RuneCountInString(title) > TitleMax:
		p = append(p, Problem{Code: CodeTitleTooLong})
	}
	if utf8.RuneCountInString(d.Description) > DescriptionMax {
		p = append(p, Problem{Code: CodeDescriptionTooLong})
	}
	if d.Cover != "" && !validCover(d.Cover) || !validTitleCovers(d.TitleCovers) {
		p = append(p, Problem{Code: CodeCoverUnknown})
	}
	if len(d.Items) == 0 {
		p = append(p, Problem{Code: CodeNoItems})
	}
	for i, it := range d.Items {
		for _, code := range itemProblems(it, lim) {
			p = append(p, Problem{Item: i + 1, Code: code})
		}
		for j, t := range it.Tracks {
			for _, code := range trackProblems(t, it.Chapter != "", lim) {
				p = append(p, Problem{Item: i + 1, Track: j + 1, Code: code})
			}
		}
	}
	return p
}

// trackProblems checks one track of a chapter with several as an item's own track.
// A track the edited chapter already has keeps its audio, so only a stream address
// it carries is checked; the server finds it by key when the card is saved.
func trackProblems(t Track, edited bool, lim Limits) []string {
	var codes []string
	title := strings.TrimSpace(t.Title)
	switch {
	case title == "":
		codes = append(codes, CodeItemTitleMissing)
	case utf8.RuneCountInString(title) > TitleMax:
		codes = append(codes, CodeItemTitleTooLong)
	}
	codes = append(codes, iconProblems(Item{Icon: t.Icon, WebIcon: t.WebIcon})...)
	switch {
	case t.Key != "" && !edited:
		return append(codes, CodeItemSourceMissing) // a kept track only exists on an edited card
	case t.Key != "" && t.Stream != nil:
		return append(codes, streamProblems(*t.Stream)...)
	case t.Key != "":
		return codes
	}
	return append(codes, sourceProblems(t.Audio, t.Stream, t.Upload != "" || t.Copy != nil, lim)...)
}

func itemProblems(it Item, lim Limits) []string {
	var codes []string
	title := strings.TrimSpace(it.Title)
	switch {
	case title == "":
		codes = append(codes, CodeItemTitleMissing)
	case utf8.RuneCountInString(title) > TitleMax:
		codes = append(codes, CodeItemTitleTooLong)
	}
	codes = append(codes, labelProblems(it.Label)...)
	codes = append(codes, iconProblems(it)...)
	if it.TrackCount() > lim.Tracks {
		codes = append(codes, CodeChapterTooManyTracks)
	}
	switch {
	case len(it.Tracks) > 0:
		if it.Audio != nil || it.Stream != nil || it.Upload != "" || it.Copy != nil || it.Kept != nil {
			codes = append(codes, CodeSourceAndTracks)
		}
	case it.Kept != nil && it.Chapter != "" && it.Audio == nil && it.Stream == nil:
		// a chapter of an edited card that keeps its tracks; the server checks it on save
	default:
		codes = append(codes, sourceProblems(it.Audio, it.Stream, it.Upload != "" || it.Copy != nil, lim)...)
	}
	return codes
}

// sourceProblems checks one track's audio: exactly one of an upload's reference or a
// stream, or an upload or a copied piece still on its way (pending).
func sourceProblems(audio *AudioRef, stream *Stream, pending bool, lim Limits) []string {
	switch {
	case audio == nil && stream == nil && pending:
		return []string{CodeAudioPending}
	case (audio == nil) == (stream == nil):
		return []string{CodeItemSourceMissing}
	case audio != nil:
		return audioProblems(*audio, lim)
	default:
		return streamProblems(*stream)
	}
}

func iconProblems(it Item) []string {
	var codes []string
	if it.Icon != "" && !ValidIconRef(it.Icon) {
		codes = append(codes, CodeIconInvalid)
	}
	if it.WebIcon != "" && !ValidWebIconURL(it.WebIcon) {
		codes = append(codes, CodeWebIconInvalid)
	}
	return codes
}

func audioProblems(a AudioRef, lim Limits) []string {
	var codes []string
	if !yoto.ValidAudioHash(a.SHA256) || a.Duration < 0 || a.FileSize < 0 ||
		(a.Channels != "" && a.Channels != "mono" && a.Channels != "stereo") {
		codes = append(codes, CodeAudioRefInvalid)
	}
	if !formatName.MatchString(a.Format) {
		codes = append(codes, CodeAudioFormatMissing) // never guessed
	}
	if a.Duration > lim.TrackSeconds {
		codes = append(codes, CodeTrackTooLong)
	}
	return codes
}

func streamProblems(s Stream) []string {
	var codes []string
	if !validStreamURL(s.URL) || (s.Format != "" && !formatName.MatchString(s.Format)) {
		codes = append(codes, CodeStreamURLInvalid)
	}
	return codes
}

// labelProblems allows any printable text, including letters and emoji, as the legacy
// builder did; a label of only spaces counts as none.
func labelProblems(label string) []string {
	switch {
	case utf8.RuneCountInString(label) > LabelMax:
		return []string{CodeLabelTooLong}
	case !utf8.ValidString(label) || strings.IndexFunc(label, unicode.IsControl) >= 0:
		return []string{CodeLabelInvalid}
	}
	return nil
}

// validStreamURL accepts an http(s) address, including home-network ones. Whether
// it answers is the stream checker's job, not the builder's.
// ValidWebIconURL reports whether raw is an address a card may carry as a web icon: the
// same rule as a stream address.
func ValidWebIconURL(raw string) bool { return validStreamURL(raw) }

func validStreamURL(raw string) bool {
	if raw == "" || len(raw) > maxStreamURL || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}
