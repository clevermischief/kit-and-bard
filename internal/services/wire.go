package services

// The media-catalog profile's answers as they travel (major 1). Fields a service adds later
// are ignored; optional ones may be missing. internal/services/testdata holds the copy of
// the contract these follow, and a test reads every one of its examples with these types.

type wireConnection struct {
	Format   string        `json:"format"`
	Version  int           `json:"version"`
	Name     string        `json:"name"`
	Profiles []wireProfile `json:"profiles"`
	Grants   []string      `json:"grants"`
}

type wireProfile struct {
	ID       string   `json:"id"`
	Major    int      `json:"major"`
	Features []string `json:"features"`
}

type wireSources struct {
	Sources []wireSource `json:"sources"`
}

type wireSource struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Kinds []string `json:"kinds"`
	Icon  bool     `json:"icon"`
	Files bool     `json:"files"`
}

type wireItems struct {
	Items      []wireItem `json:"items"`
	NextCursor *string    `json:"next_cursor"`
}

type wireItem struct {
	ID                 string         `json:"id"`
	Source             string         `json:"source"`
	Kind               string         `json:"kind"`
	Title              string         `json:"title"`
	Authors            []string       `json:"authors"`
	Narrators          []string       `json:"narrators"`
	AddedAt            string         `json:"added_at"`
	Series             string         `json:"series"`
	Year               string         `json:"year"`
	Genres             []string       `json:"genres"`
	Tags               []string       `json:"tags"`
	DurationSeconds    float64        `json:"duration_seconds"`
	DurationPrecision  string         `json:"duration_precision"`
	Availability       string         `json:"availability"`
	AvailabilityReason string         `json:"availability_reason"`
	Cover              bool           `json:"cover"`
	Listeners          []wireListener `json:"listeners"`
	Layouts            []string       `json:"layouts"`
	PartsCount         int            `json:"parts_count"`
	Description        string         `json:"description"`
	Parts              []wirePart     `json:"parts"`
	Files              bool           `json:"files"`
}

type wireListener struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type wirePart struct {
	Number          int     `json:"number"`
	Title           string  `json:"title"`
	DurationSeconds float64 `json:"duration_seconds"`
}

type wireStreams struct {
	Streams []wireStream `json:"streams"`
}

type wireStream struct {
	ID          string        `json:"id"`
	Item        string        `json:"item"`
	URL         string        `json:"url"`
	ContentType string        `json:"content_type"`
	Title       string        `json:"title"`
	Listener    *wireListener `json:"listener"`
	Part        *wirePart     `json:"part"`
}

// wireStreamRequest asks for a title's address. A field left out is left to the service:
// no listener means whoever's player it is, no layout means one address for the whole title.
type wireStreamRequest struct {
	Listener string `json:"listener,omitempty"`
	Layout   string `json:"layout,omitempty"`
}

// The playback-sessions profile's answer as it travels (major 1). testdata/playback-sessions
// holds the copy of the contract these follow.

type wireSessions struct {
	Sessions []wireSession `json:"sessions"`
}

type wireSession struct {
	ID         string        `json:"id"`
	ItemID     string        `json:"item_id"`
	SourceID   string        `json:"source_id"`
	Listener   *wireListener `json:"listener"`
	StreamIDs  []string      `json:"stream_ids"`
	State      string        `json:"state"`
	Part       *wirePart     `json:"part"`
	Clocks     []wireClock   `json:"clocks"`
	Rate       float64       `json:"rate"`
	ObservedAt string        `json:"observed_at"`
	Controls   []string      `json:"controls"` // the transport and rate features
}

type wireClock struct {
	Scope      string  `json:"scope"`
	PositionMS float64 `json:"position_ms"`
	DurationMS float64 `json:"duration_ms"`
}

// The transport and rate features: a command to a session and its answer.

type wireSkip struct {
	Seconds int `json:"seconds"`
}

type wireRate struct {
	Rate float64 `json:"rate"`
}

type wireDone struct {
	Done bool `json:"done"`
}

type wireSpeeds struct {
	Rate  float64    `json:"rate"`
	Range *wireRange `json:"range"`
	Rates []float64  `json:"rates"`
}

type wireRange struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Step float64 `json:"step"`
}
