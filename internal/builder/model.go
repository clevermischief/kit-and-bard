// Package builder is the pure core of the MYO card builder: it tidies titles, checks
// a draft against Yoto's limits, plans how a long book spreads over several cards and
// assembles each card body. It does no I/O; uploads and API calls live elsewhere.
package builder

import (
	"errors"
	"strconv"
	"strings"
)

// Limits are Yoto's MYO limits as the builder applies them: the figures Yoto's support
// article publishes, not yet checked by a test upload.
type Limits struct {
	Tracks       int     // tracks per card
	TrackSeconds float64 // length of one track
	CardSeconds  float64 // total length of one card's uploaded audio
	UploadBytes  int64   // one audio file
	CardBytes    int64   // total size of one card's uploaded audio
}

// DefaultLimits returns the published limits: 100 tracks, 100 MB or 60 minutes a track,
// 500 MB or 5 hours a card.
func DefaultLimits() Limits {
	return Limits{Tracks: 100, TrackSeconds: 60 * 60, CardSeconds: 5 * 60 * 60, UploadBytes: 100 << 20, CardBytes: 500 << 20}
}

// TitleMax is the longest card or track title, in characters.
const TitleMax = 140

// Draft is a card being built: whole files and streams, one chapter each, or a
// chapter of several tracks.
type Draft struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	// Cover is a ready-made cover's name, such as "star_green", where either half may be
	// "random", or the address of a picture the parent uploaded. Empty means a
	// random one for a new card, and no change on an edit.
	Cover    string `json:"cover,omitempty"`
	Loudnorm bool   `json:"loudnorm"` // default for new uploads; off keeps the file's own loudness
	Items    []Item `json:"items"`
	// TitleCovers are the covers of the connected titles added to the card, offered when its
	// own cover is made. They only ever name pictures this server passes on.
	TitleCovers []TitleCover `json:"title_covers,omitempty"`
	// AutoAdd asks the server to add a new card to the account once every file is ready and
	// nothing is left to fix, with the page open or closed. An edited card ignores it.
	AutoAdd bool `json:"auto_add,omitempty"`
}

// TitleCover is a connected title's cover, by its address on this server.
type TitleCover struct {
	Title string `json:"title"`
	Image string `json:"image"`
}

// Item is one chapter. It holds one track (an uploaded file or an internet stream) or,
// with Tracks, several.
type Item struct {
	Title    string    `json:"title"`
	Label    string    `json:"label,omitempty"`    // what the player shows for the chapter; "" numbers it
	Icon     string    `json:"icon,omitempty"`     // "yoto:#<mediaId>", shown on the chapter and its track
	WebIcon  string    `json:"web_icon,omitempty"` // a web icon's address (iconUrl16x16), never hosted here
	Loudnorm *bool     `json:"loudnorm,omitempty"` // overrides Draft.Loudnorm for this upload
	Audio    *AudioRef `json:"audio,omitempty"`
	Stream   *Stream   `json:"stream,omitempty"`
	Upload   string    `json:"upload,omitempty"` // Yoto upload ID while the file transcodes
	Copy     *Copy     `json:"copy,omitempty"`   // a piece on its way: a connected title's or a kept file's
	// Chapter is the key of the chapter this item came from when a published card is being
	// edited; Kept is set when that chapter keeps its tracks exactly as they are.
	Chapter string `json:"chapter,omitempty"`
	Kept    *Kept  `json:"kept,omitempty"`
	// Track is the key of an edited chapter's one track, so it keeps its key when the
	// chapter becomes one of several tracks.
	Track string `json:"track,omitempty"`
	// Tracks are the chapter's tracks, in order. The item's own source (audio,
	// stream, upload or kept) must then be empty. On an edited chapter a track with a Key is
	// one the chapter has; the rest are new.
	Tracks []Track `json:"tracks,omitempty"`
}

// Track is one track of a chapter with several: its own title, an icon of its own
// or the chapter's, and an uploaded file or a stream, as an item's.
type Track struct {
	// Key names a track the edited chapter already has: its audio and every field the
	// builder does not set stay as Yoto has them; Kept describes it. "" is a new track.
	Key      string    `json:"key,omitempty"`
	Kept     *Kept     `json:"kept,omitempty"`
	Title    string    `json:"title"`
	Icon     string    `json:"icon,omitempty"`
	WebIcon  string    `json:"web_icon,omitempty"`
	Loudnorm *bool     `json:"loudnorm,omitempty"`
	Audio    *AudioRef `json:"audio,omitempty"`
	Stream   *Stream   `json:"stream,omitempty"`
	Upload   string    `json:"upload,omitempty"`
	Copy     *Copy     `json:"copy,omitempty"`
}

// Copy is a piece of a connected service's title on its way onto the card: the copy
// job, the title and the piece, until Yoto's reference arrives in Audio. Seconds and Bytes
// are the service's plan, so the several-cards split counts the piece before then. It never
// holds an address or a key.
//
// A piece made from a file kept in Studio files has no service: Media names the file
// and Name is what it was called, From and To are the stretch of it in seconds, and Tempo is
// the speed it was made to play at, in hundredths (0 as recorded). Seconds is then how long
// the piece plays for. These stay beside Audio, so a parent can see what a chapter's audio
// was made from and how it was changed.
type Copy struct {
	Job     string  `json:"job"`
	Service int64   `json:"service"`
	Item    string  `json:"item"`
	Piece   string  `json:"piece"`
	Layout  string  `json:"layout"`
	Target  int     `json:"target,omitempty"` // seconds, for chunks
	Seconds float64 `json:"seconds"`
	Bytes   int64   `json:"bytes,omitempty"` // 0 when the service did not say exactly
	Media   int64   `json:"media,omitempty"`
	Name    string  `json:"name,omitempty"`
	From    float64 `json:"from,omitempty"`
	To      float64 `json:"to,omitempty"`
	Tempo   int     `json:"tempo,omitempty"`
}

// copyBitrate estimates a piece's size from its length when the service gave none: the
// 192 kbit/s MP3 it is asked for.
const copyBitrate = 192000 / 8

// pending reports whether c still stands in for audio: a piece with no reference yet.
func (c *Copy) pending(audio *AudioRef) bool { return c != nil && audio == nil }

func (c *Copy) bytes() int64 {
	if c.Bytes > 0 {
		return c.Bytes
	}
	return int64(c.Seconds * copyBitrate)
}

// Seconds is the track's uploaded audio length; a stream counts for nothing.
func (t Track) Seconds() float64 {
	switch {
	case t.Kept != nil:
		return t.Kept.Seconds
	case t.Audio != nil:
		return t.Audio.Duration
	case t.Copy.pending(t.Audio):
		return t.Copy.Seconds
	}
	return 0
}

// Bytes is the track's transcoded size; a stream counts for nothing.
func (t Track) Bytes() int64 {
	switch {
	case t.Kept != nil:
		return t.Kept.Bytes
	case t.Audio != nil:
		return t.Audio.FileSize
	case t.Copy.pending(t.Audio):
		return t.Copy.bytes()
	}
	return 0
}

// Kept describes a chapter of an edited card whose tracks stay untouched, such as one with
// several tracks. The server fills it from the card and checks it again on save.
type Kept struct {
	Tracks  int     `json:"tracks"`
	Seconds float64 `json:"seconds"`
	Bytes   int64   `json:"bytes"`
}

// AudioRef is an upload Yoto has transcoded. Only the reference is kept, never the
// audio; Format is the one Yoto returned, or the player skips the track.
type AudioRef struct {
	SHA256   string  `json:"sha256"`
	Format   string  `json:"format"`
	Channels string  `json:"channels,omitempty"` // "mono" or "stereo"
	Duration float64 `json:"duration"`           // seconds
	FileSize int64   `json:"file_size"`          // transcoded bytes
	Loudnorm bool    `json:"loudnorm"`           // how it was transcoded
}

// Stream is an internet or home-network stream. It has no length or size: how long a
// stream plays is the player's choice, and a stream track must not carry either.
type Stream struct {
	URL    string `json:"url"`
	Format string `json:"format,omitempty"` // "mp3" or "aac" when the check found it
}

// LoudnormFor reports whether item i's upload asks Yoto to normalise loudness.
func (d Draft) LoudnormFor(i int) bool {
	if i >= 0 && i < len(d.Items) && d.Items[i].Loudnorm != nil {
		return *d.Items[i].Loudnorm
	}
	return d.Loudnorm
}

// Seconds is the item's uploaded audio length, its tracks' included; a stream counts for
// nothing.
func (it Item) Seconds() float64 {
	total := 0.0
	switch {
	case it.Kept != nil:
		total = it.Kept.Seconds
	case it.Audio != nil:
		total = it.Audio.Duration
	case it.Copy.pending(it.Audio):
		total = it.Copy.Seconds
	}
	for _, t := range it.Tracks {
		total += t.Seconds()
	}
	return total
}

// Bytes is the item's transcoded size, its tracks' included; a stream counts for nothing.
func (it Item) Bytes() int64 {
	var total int64
	switch {
	case it.Kept != nil:
		total = it.Kept.Bytes
	case it.Audio != nil:
		total = it.Audio.FileSize
	case it.Copy.pending(it.Audio):
		total = it.Copy.bytes()
	}
	for _, t := range it.Tracks {
		total += t.Bytes()
	}
	return total
}

// TrackCount is how many tracks the item puts on a card: its Tracks, or else its own one
// (or a kept chapter's).
func (it Item) TrackCount() int {
	switch {
	case len(it.Tracks) > 0:
		return len(it.Tracks)
	case it.Kept != nil && it.Kept.Tracks > 0:
		return it.Kept.Tracks
	}
	return 1
}

// ErrInvalid is wrapped by Problems.
var ErrInvalid = errors.New("invalid card draft")

// Problem is one thing wrong with a draft, as a code the web app translates.
type Problem struct {
	Item  int    `json:"item"`            // 1-based item number; 0 for the card itself
	Track int    `json:"track,omitempty"` // 1-based track of the item's Tracks; 0 for the item
	Code  string `json:"code"`
}

// Problems lists everything wrong with a draft at once, so the page can show it all.
type Problems []Problem

func (p Problems) Error() string {
	codes := make([]string, len(p))
	for i, problem := range p {
		codes[i] = problem.Code
		if problem.Item > 0 {
			codes[i] += " (item " + strconv.Itoa(problem.Item)
			if problem.Track > 0 {
				codes[i] += " track " + strconv.Itoa(problem.Track)
			}
			codes[i] += ")"
		}
	}
	return "invalid card draft: " + strings.Join(codes, ", ")
}

func (p Problems) Unwrap() error { return ErrInvalid }
