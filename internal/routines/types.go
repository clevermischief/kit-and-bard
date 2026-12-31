package routines

import "time"

// Status of a run. Waiting and Running are active; the rest are final.
type Status string

const (
	StatusWaiting     Status = "waiting"
	StatusRunning     Status = "running"
	StatusDone        Status = "done"
	StatusYielded     Status = "yielded"
	StatusCancelled   Status = "cancelled"
	StatusSuperseded  Status = "superseded"
	StatusSkipped     Status = "skipped"
	StatusInterrupted Status = "interrupted"
	StatusFailed      Status = "failed"
)

// Active reports whether a run with this status is still going.
func (s Status) Active() bool { return s == StatusWaiting || s == StatusRunning }

// Player is what the machine needs from one projected player.
type Player struct {
	Online       bool
	Model        string
	CardID       string
	ChapterKey   string
	TrackKey     string
	Presence     string // physical, remote, alarm or empty
	Playback     string // playing, paused, stopped or unknown
	VolumeStep   *int
	VolumeMax    *int   // the player's limit in force now, day or night (0-16)
	Position     *int64 // seconds, as of PositionAt
	Duration     *int64 // track length in seconds
	PositionAt   time.Time
	SleepActive  bool
	SleepSeconds int64
	Stream       bool       // the current track is a stream
	Part         StreamPart // where a connected service says the stream is
}

// Command is one player command the runtime sends with the player's current revision.
type Command struct {
	Action      string `json:"action"` // volume_set, night_light, sleep_timer, pause, stop, card_start
	Level       int    `json:"level,omitempty"`
	Colour      string `json:"colour,omitempty"`
	Seconds     int    `json:"seconds,omitempty"`
	CardID      string `json:"card_id,omitempty"`
	ChapterKey  string `json:"chapter_key,omitempty"`
	TrackKey    string `json:"track_key,omitempty"`
	FromStart   bool   `json:"from_start,omitempty"`   // card_start at second zero
	NextChapter bool   `json:"next_chapter,omitempty"` // the runtime resolves the chapter
}

// idempotent commands may be sent again after a restart; a card start or pause may not.
func (c Command) idempotent() bool {
	return c.Action == "volume_set" || c.Action == "night_light" || c.Action == "sleep_timer"
}

// Outcome of sending a command.
type Outcome string

const (
	ResultSent      Outcome = "sent"      // handed to the player
	ResultUncertain Outcome = "uncertain" // may have been sent; never resent
	ResultRetry     Outcome = "retry"     // not sent (state changed or busy); send again later
	ResultFailed    Outcome = "failed"    // cannot be sent
	ResultFinished  Outcome = "finished"  // next chapter: the card has no chapter after the last one
)

// Result reports a sent command; ChapterKey and TrackKey are what a card start resolved to.
type Result struct {
	Outcome    Outcome
	ChapterKey string
	TrackKey   string
}

// InputKind says what happened.
type InputKind int

const (
	InputObserve InputKind = iota // a new player report
	InputTick                     // a deadline came
	InputResult                   // the pending command was handled
	InputCancel                   // cancelled from the dashboard
	InputSkip                     // skip the current step
	InputParent                   // a parent's dashboard command on this player
)

// Input is one event for a run. Player is always the latest projection.
type Input struct {
	Kind   InputKind
	Player Player
	Result Result
	Action string // InputParent: the dashboard action, e.g. "pause", "stop", "pause_all"
}

// Output is what the runtime does after Advance: send Command, start routine Chain next.
type Output struct {
	Command *Command
	Chain   int64
}

// Note is a short event shown on the run, as a code the web app translates.
type Note struct {
	Code  string `json:"code"`
	Value string `json:"value,omitempty"`
	// At is when it happened (Unix ms), so a run reads as a timeline.
	At int64 `json:"at,omitempty"`
}

// Seen is the player state at the previous report, to tell what changed.
type Seen struct {
	Known    bool   `json:"known"`
	CardID   string `json:"card_id,omitempty"`
	Presence string `json:"presence,omitempty"`
	Playback string `json:"playback,omitempty"`
	Volume   *int   `json:"volume,omitempty"`
	Max      *int   `json:"max,omitempty"`
}

// StepState is the current step's progress. Times are absolute so a restart can resume.
type StepState struct {
	Phase        string    `json:"phase,omitempty"`
	Deadline     time.Time `json:"deadline,omitzero"`
	IdleUntil    time.Time `json:"idle_until,omitzero"`
	NextAt       time.Time `json:"next_at,omitzero"`
	Outbox       *Command  `json:"outbox,omitempty"`
	Pending      bool      `json:"pending,omitempty"`
	Retries      int       `json:"retries,omitempty"`
	Card         string    `json:"card,omitempty"`
	Chapter      string    `json:"chapter,omitempty"`
	Track        string    `json:"track,omitempty"`
	StartChapter string    `json:"start_chapter,omitempty"`
	StartTrack   string    `json:"start_track,omitempty"`
	Position     int64     `json:"position,omitempty"`
	Length       int64     `json:"length,omitempty"`
	SeenAt       time.Time `json:"seen_at,omitzero"`
	Stream       bool      `json:"stream,omitempty"`
	Part         int       `json:"part,omitempty"`   // the stream's chapter, as a service said
	PartAt       time.Time `json:"part_at,omitzero"` // when it last changed on this track
	Rate         float64   `json:"rate,omitempty"`   // how fast the stream's chapter plays
	Inside       bool      `json:"inside,omitempty"` // the pause came inside a stream
	Used         int       `json:"used,omitempty"`
	Heard        int64     `json:"heard,omitempty"`
	From         int       `json:"from,omitempty"`
	Level        int       `json:"level,omitempty"`
}

// Run is one routine running on one player; it is saved whole after every change.
type Run struct {
	RoutineID    int64     `json:"routine_id"`
	Name         string    `json:"name"`
	PlayerID     string    `json:"player_id"`
	Scheduled    bool      `json:"scheduled"`
	Slot         string    `json:"slot,omitempty"`
	Depth        int       `json:"depth"`
	Steps        []Step    `json:"steps"`
	Status       Status    `json:"status"`
	Step         int       `json:"step"`
	Detail       string    `json:"detail,omitempty"`
	Notes        []Note    `json:"notes,omitempty"`
	StartedAt    time.Time `json:"started_at"`
	EndedAt      time.Time `json:"ended_at,omitzero"`
	WaitUntil    time.Time `json:"wait_until,omitzero"`
	OfflineSince time.Time `json:"offline_since,omitzero"`
	ChildVolume  bool      `json:"child_volume,omitempty"`
	OursUntil    time.Time `json:"ours_until,omitzero"`
	ParentUntil  time.Time `json:"parent_until,omitzero"`
	Seen         Seen      `json:"seen"`
	S            StepState `json:"state"`
}

// Start describes a new run. The steps are copied, so editing the routine later does not
// change a run already going.
type Start struct {
	SlotStart time.Time // Scheduled instant, even if discovery was late. Zero for runs without a slot.
	RoutineID int64
	Name      string
	Steps     []Step
	PlayerID  string
	Slot      string
	Scheduled bool
	Depth     int
}
