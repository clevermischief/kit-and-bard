package studio

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxCoverPictures = 9
	maxCoverTexts    = 8
	maxCoverText     = 200 // characters in one piece of text
	maxSeriesName    = 80
	maxSeriesNumber  = 6
	maxSeriesLooks   = 300 // offered in the editor
)

// CoverDesign is how a cover was made: the pictures, words and marks as they are, not drawn
// into one another, so each can still be changed later. Yoto only ever has the finished
// picture.
type CoverDesign struct {
	Version    int                  `json:"version"` // 1
	Background CoverBackground      `json:"background"`
	Pictures   []CoverDesignPicture `json:"pictures"`
	Texts      []CoverDesignText    `json:"texts,omitempty"`
	Mark       *CoverMark           `json:"mark,omitempty"`
}

// CoverBackground fills the card where no picture does. Colour is "#rrggbb", used by "colour".
type CoverBackground struct {
	Kind   string `json:"kind"` // "blend", "mirror", "soft" or "colour"
	Colour string `json:"colour"`
}

// CoverDesignPicture is a picture on the card: X and Y are its centre and Width its width, as
// fractions of the card's width (X, Width) and height (Y). The picture itself is kept whole:
// the crop is the part shown, as fractions of it, and that part is flipped, turned and cut to
// a shape when the cover is drawn.
type CoverDesignPicture struct {
	Picture    string  `json:"picture"` // SHA-256 of a picture kept here
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Width      float64 `json:"width"`
	Turn       float64 `json:"turn"` // degrees, clockwise
	Flip       bool    `json:"flip"` // left for right, before it is turned
	CropX      float64 `json:"crop_x"`
	CropY      float64 `json:"crop_y"`
	CropWidth  float64 `json:"crop_width"`
	CropHeight float64 `json:"crop_height"`
	Shape      string  `json:"shape"` // "none", "rounded", "circle", "arch", "heart" or "star"
}

// CoverDesignText is words on the card: X and Y are their centre, and Size the letters' size as
// a fraction of the card's width.
type CoverDesignText struct {
	Text   string  `json:"text"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Size   float64 `json:"size"`
	Font   string  `json:"font"`
	Colour string  `json:"colour"`
	Effect string  `json:"effect"` // "none", "shadow" or "outline"
}

// CoverMark shows which book of a series the card is.
type CoverMark struct {
	Kind   string `json:"kind"` // "corner", "ribbon" or "spine"
	At     string `json:"at"`   // "top-left", "top-right", "bottom-left" or "bottom-right"; a ribbon uses its half up or down, a spine its half left or right
	Name   string `json:"name"`
	Number string `json:"number"`
	Colour string `json:"colour"`
	Font   string `json:"font"`
}

// CoverSeries is how a series was last marked, so its next book looks the same.
type CoverSeries struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Colour string `json:"colour"`
	Font   string `json:"font"`
}

// SeriesKey is a series name as it is looked up: spacing and capitals make no difference.
func SeriesKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// Series is the look to remember from the design, if it marks a named series.
func (d CoverDesign) Series() (CoverSeries, bool) {
	if d.Mark == nil || SeriesKey(d.Mark.Name) == "" {
		return CoverSeries{}, false
	}
	return CoverSeries{Name: strings.TrimSpace(d.Mark.Name), Kind: d.Mark.Kind, At: d.Mark.At, Colour: d.Mark.Colour, Font: d.Mark.Font}, true
}

var coverColour = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func coverFonts() []string { return []string{"round", "story", "comic", "hand", "plain"} }

func validDesign(d CoverDesign) bool {
	return d.Version == 1 && slices.Contains([]string{"blend", "mirror", "soft", "colour"}, d.Background.Kind) && coverColour.MatchString(d.Background.Colour) &&
		len(d.Pictures) >= 1 && len(d.Pictures) <= maxCoverPictures && !slices.ContainsFunc(d.Pictures, badPicture) &&
		len(d.Texts) <= maxCoverTexts && !slices.ContainsFunc(d.Texts, badText) && (d.Mark == nil || validMark(*d.Mark))
}

func badPicture(p CoverDesignPicture) bool {
	return !pictureDigest.MatchString(p.Picture) || p.X < -20 || p.X > 20 || p.Y < -20 || p.Y > 20 || p.Width < 0.05 || p.Width > 20 ||
		p.Turn < -180 || p.Turn > 180 || badCrop(p.CropX, p.CropWidth) || badCrop(p.CropY, p.CropHeight) ||
		!slices.Contains([]string{"none", "rounded", "circle", "arch", "heart", "star"}, p.Shape)
}

// badCrop allows the last digit of a fraction to differ.
func badCrop(start, size float64) bool { return start < 0 || size < 0.01 || start+size > 1.000001 }

func badText(t CoverDesignText) bool {
	return strings.TrimSpace(t.Text) == "" || utf8.RuneCountInString(t.Text) > maxCoverText || t.X < 0 || t.X > 1 || t.Y < 0 || t.Y > 1 || t.Size < 0.02 || t.Size > 0.6 ||
		!slices.Contains(coverFonts(), t.Font) || !coverColour.MatchString(t.Colour) || !slices.Contains([]string{"none", "shadow", "outline"}, t.Effect)
}

func validMark(m CoverMark) bool {
	return slices.Contains([]string{"corner", "ribbon", "spine"}, m.Kind) && slices.Contains([]string{"top-left", "top-right", "bottom-left", "bottom-right"}, m.At) &&
		utf8.RuneCountInString(m.Name) <= maxSeriesName && utf8.RuneCountInString(m.Number) <= maxSeriesNumber &&
		coverColour.MatchString(m.Colour) && slices.Contains(coverFonts(), m.Font)
}
