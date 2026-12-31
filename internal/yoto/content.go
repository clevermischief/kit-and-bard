package yoto

// Card is the body of POST /content: a MYO card with its chapters and tracks.
// Stream tracks omit duration and fileSize so physical linking succeeds.
type Card struct {
	CardID   string       `json:"cardId,omitempty"` // set to edit an existing card
	Title    string       `json:"title"`
	Metadata CardMetadata `json:"metadata"`
	Content  CardContent  `json:"content"`
}

// CardMetadata holds the card's description, cover and totals.
type CardMetadata struct {
	Description string     `json:"description,omitempty"`
	Cover       *CardCover `json:"cover,omitempty"`
	Media       CardMedia  `json:"media"`
}

// CardCover is the card's cover picture. Yoto's own sample code sets only the large one.
type CardCover struct {
	ImageL string `json:"imageL"`
}

// CardMedia is the card's total length in seconds and size in bytes.
type CardMedia struct {
	Duration float64 `json:"duration"`
	FileSize int64   `json:"fileSize"`
}

// CardContent is the playable part of a card.
type CardContent struct {
	PlaybackType string        `json:"playbackType"` // "linear"
	Version      string        `json:"version"`      // "1"
	Config       ContentConfig `json:"config"`
	Chapters     []Chapter     `json:"chapters"`
}

// ContentConfig is the card's playback settings.
type ContentConfig struct {
	ResumeTimeout int `json:"resumeTimeout"` // seconds; the Yoto app writes 2592000
}

// Chapter is one knob stop on the player. Duration and FileSize are the sums of its tracks.
type Chapter struct {
	Key          string   `json:"key"`
	Title        string   `json:"title"`
	OverlayLabel string   `json:"overlayLabel,omitempty"`
	Duration     float64  `json:"duration,omitempty"`
	FileSize     int64    `json:"fileSize,omitempty"`
	Display      *Display `json:"display,omitempty"`
	Tracks       []Track  `json:"tracks"`
}

// Track is one audio file or stream inside a chapter.
type Track struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Type     string `json:"type"`   // "audio" (uploaded) or "stream"
	Format   string `json:"format"` // for "audio", the transcoded format Yoto returned
	Channels string `json:"channels,omitempty"`
	TrackURL string `json:"trackUrl"` // "yoto:#<sha256>" for uploaded audio
	// Duration and FileSize must stay empty on a "stream" track: such a card saves but
	// fails to link.
	Duration     float64  `json:"duration,omitempty"`
	FileSize     int64    `json:"fileSize,omitempty"`
	OverlayLabel string   `json:"overlayLabel,omitempty"`
	Display      *Display `json:"display,omitempty"`
}

// Display is the 16×16 icon shown on the player: a static one as "yoto:#<mediaId>", and
// a web icon's address.
type Display struct {
	Icon16x16    string `json:"icon16x16,omitempty"`
	IconURL16x16 string `json:"iconUrl16x16,omitempty"` // a web icon, fetched by the player
}
