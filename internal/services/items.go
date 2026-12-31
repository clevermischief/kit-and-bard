package services

import (
	"log/slog"
	"math"
	"mime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// How a title's addresses can be asked for.
const (
	LayoutSingle  = "single"   // one address for the whole title
	LayoutPerPart = "per_part" // one address for each part
)

const (
	maxTitle     = 500
	maxPerson    = 200
	maxPeople    = 20
	maxSources   = 100
	maxListeners = 50
	maxParts     = 2000
)

// Source is where titles come from, named as the service names it.
type Source struct {
	ID    string
	Name  string
	Kinds []string
	Icon  bool // the service has a picture for it
	Files bool // its titles may be copied in general
}

// Listener is a person a title can play for.
type Listener struct {
	ID    string
	Label string
}

// Part is one chapter or track of a title, counted from 1 in playing order.
type Part struct {
	Number  int
	Title   string
	Seconds int
}

// Item is one title of a catalog, checked and bounded: text is cut to a length the pages
// can show, and what does not follow the contract is left out.
type Item struct {
	ID          string
	Source      string
	Kind        string
	Title       string
	Authors     []string
	Narrators   []string
	AddedAt     int64  // when the household added it, Unix milliseconds, or 0 when not said
	Series      string // in the service's words, such as "The River Books #2", or ""
	Seconds     int    // 0 when the service gave no length
	Approximate bool   // the length is not said to be exact
	Available   bool
	Reason      string // why it is unavailable, in the service's words, or ""
	Cover       bool
	Listeners   []Listener
	Layouts     []string
	PartsCount  int
	Description string
	Parts       []Part
	Files       bool // the key may copy this title's audio
}

// ItemList is the titles read from a service. Truncated says the service had more than
// were read.
type ItemList struct {
	Items     []Item
	Truncated bool
}

// ItemFilter narrows a list to one source, one kind or both; empty fields narrow nothing.
type ItemFilter struct {
	Source string
	Kind   string
}

// StreamRequest asks for a title's address. An empty Listener leaves who is listening to
// the service each time a player plays it; an empty Layout is one address for the title.
type StreamRequest struct {
	Listener string
	Layout   string
}

// Stream is one address a player plays. The address may be a secret: it is handed to the
// builder and never logged.
type Stream struct {
	Title  string
	URL    string
	Format string // "mp3", "aac", or "" to leave it to the stream check
}

func (Stream) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Streams is the address or addresses made for one title. Like one Stream, the list never
// prints into a log.
type Streams []Stream

func (Streams) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Kinds lists the kinds of title the profile defines.
func Kinds() []string {
	return []string{"audiobook", "music", "podcast", "radio", "video", "other"}
}

// kindOf keeps a kind the profile defines; any other is "other".
func kindOf(kind string) string {
	if slices.Contains(Kinds(), kind) {
		return kind
	}
	return "other"
}

func kindsFrom(kinds []string) []string {
	out := []string{}
	for _, kind := range kinds {
		if kind = kindOf(kind); !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	return out
}

func validLayout(layout string) bool { return layout == LayoutSingle || layout == LayoutPerPart }

// layoutsFrom keeps the layouts the profile defines; a title that names none has the one
// every title has.
func layoutsFrom(layouts []string) []string {
	out := []string{}
	for _, layout := range layouts {
		if validLayout(layout) && !slices.Contains(out, layout) {
			out = append(out, layout)
		}
	}
	if len(out) == 0 {
		return []string{LayoutSingle}
	}
	return out
}

func listenersFrom(listeners []wireListener) []Listener {
	out := []Listener{}
	for _, w := range listeners {
		label := clip(w.Label, 100)
		known := slices.ContainsFunc(out, func(l Listener) bool { return l.ID == w.ID })
		if validID(w.ID) && label != "" && !known && len(out) < maxListeners {
			out = append(out, Listener{ID: w.ID, Label: label})
		}
	}
	return out
}

func partsFrom(parts []wirePart) []Part {
	out := []Part{}
	for _, w := range parts {
		if w.Number >= 1 && w.Number <= 100000 && len(out) < maxParts {
			out = append(out, Part{Number: w.Number, Title: clip(w.Title, maxTitle), Seconds: seconds(w.DurationSeconds)})
		}
	}
	return out
}

// seconds is a length as whole seconds, or 0 for none or one that cannot be right.
func seconds(length float64) int {
	if length <= 0 || length > 1e9 {
		return 0
	}
	return int(math.Round(length))
}

// addedAt reads when a title was added, or 0 for no date or one that cannot be read.
func addedAt(text string) int64 {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return 0
	}
	return max(at.UnixMilli(), 0)
}

// itemFrom checks one title. One without a usable id or a title cannot be shown or asked
// for, so it is left out.
func itemFrom(w wireItem) (Item, bool) {
	title := clip(w.Title, maxTitle)
	if !validID(w.ID) || title == "" {
		return Item{}, false
	}
	item := Item{ID: w.ID, Kind: kindOf(w.Kind), Title: title, Authors: clipList(w.Authors, maxPeople, maxPerson),
		Narrators: clipList(w.Narrators, maxPeople, maxPerson), AddedAt: addedAt(w.AddedAt), Series: clip(w.Series, maxPerson), Seconds: seconds(w.DurationSeconds),
		Available: w.Availability == "available", Cover: w.Cover, Listeners: listenersFrom(w.Listeners),
		Layouts: layoutsFrom(w.Layouts), Description: descriptionFrom(w.Description), Parts: partsFrom(w.Parts), Files: w.Files}
	if validID(w.Source) {
		item.Source = w.Source
	}
	item.Approximate = item.Seconds > 0 && w.DurationPrecision != "exact"
	if !item.Available {
		item.Reason = clip(w.AvailabilityReason, 200)
	}
	if w.PartsCount > 0 && w.PartsCount <= 100000 {
		item.PartsCount = w.PartsCount
	}
	return item, true
}

// CardFormat is the format a card names for a stream of this type: "mp3" for audio/mpeg,
// "aac" for audio/aac or audio/mp4, and "" for anything else, which leaves the format to
// the stream check a card's address always gets.
func CardFormat(contentType string) string {
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	switch media {
	case "audio/mpeg":
		return "mp3"
	case "audio/aac", "audio/mp4":
		return "aac"
	}
	return ""
}

// streamTitle is what a stream's chapter is called: its part's title when it stands for one
// part, else the title the service gave it, with the part's number when the part has none.
func streamTitle(w wireStream) string {
	title := clip(w.Title, maxTitle)
	if w.Part == nil {
		return title
	}
	if part := clip(w.Part.Title, maxTitle); part != "" {
		return part
	}
	return strings.TrimSpace(title + " " + strconv.Itoa(w.Part.Number))
}
