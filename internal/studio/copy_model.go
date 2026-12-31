package studio

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/builder"
	"kitandbard/internal/services"
	"kitandbard/internal/yoto"
)

// Copying a connected title's audio onto a card. The service passes on the title's
// original files; the server fetches each one it needs through the service's key into a
// spool file, makes each piece from them (an MP3 that fits goes as it is; anything else is
// cut, joined and converted to MP3 by FFmpeg), uploads it to Yoto itself and hands it
// to the same transcode follow-up as a browser upload (Sent), so states, failure codes and
// the reuse store are shared. An original goes once no unfinished piece needs it; only the
// reference and where it came from are kept (studio.db, copied_audio).

// Piece states.
const (
	PieceWaiting     = "waiting"
	PiecePreparing   = "preparing" // the service is still getting the title's files
	PieceCopying     = "copying"   // being fetched from the service or sent to Yoto
	PieceTranscoding = "transcoding"
	PieceReady       = "ready"
	PieceFailed      = "failed"
)

// Piece failure codes, which the web app translates. A call to the service that failed is
// "service_" and the services package's code.
const (
	FailNoSpace   = "copy_no_space"  // the server's disk has no room for the piece
	FailTooLarge  = "copy_too_large" // more than one upload may be
	FailShort     = "copy_short"     // the body ended before its stated length
	FailChanged   = "copy_changed"   // the service's tag is not the plan's: the audio changed
	FailCancelled = "copy_cancelled"
	FailUpload    = "upload_failed"     // Yoto did not take the file
	FailSpool     = "copy_spool"        // the spool file could not be written or read
	FailSpoolFull = "copy_spool_full"   // the original is larger than the spool may hold
	FailNeedsCut  = "copy_needs_ffmpeg" // the piece must be cut or converted, and this server has no FFmpeg
	FailConvert   = "copy_convert"      // FFmpeg could not make the piece
)

// The limits a copy asks a service to plan within: one Yoto upload. Only MP3 goes as
// it is; the service converts anything else.
const (
	maxCopyJobs    = 32              // followed at once, finished ones included
	copyPieceSlots = 2               // pieces made and sent at once
	spoolMargin    = int64(64 << 20) // room left on the disk beside an original
	maxCopyPieces  = 500             // the most one job copies, as a draft holds
	quietWindow    = 30.0            // seconds either side of a cut inside a chapter to look for a pause
	// DefaultSpoolLimit is how much the copy spool holds at once: a long book in one file.
	DefaultSpoolLimit = int64(2 << 30)
	// defaultPrepare is how long a job waits for a service to get a title's files. A service
	// may fetch one title at a time, so several long books can be ahead. fetchPrepare is the
	// shorter wait of a piece that holds a place others need.
	defaultPrepare = 2 * time.Hour
	fetchPrepare   = 15 * time.Minute
)

var (
	// ErrNoCopy means the service was built without a connected-services reader, a spool
	// folder or a way to send files to Yoto.
	ErrNoCopy = errors.New("copying unavailable")
	// ErrCopyUnknown means no copy job of that id is followed, as after a restart.
	ErrCopyUnknown = errors.New("copy job unknown")
	// ErrNeedsFFmpeg means the title must be cut or converted and this server has no FFmpeg.
	ErrNeedsFFmpeg = errors.New("copying this title needs FFmpeg")
)

// FileSource reads a connected title's originals (internal/services).
type FileSource interface {
	TitleFiles(ctx context.Context, id int64, item, listener string) (services.Files, error)
	OpenFile(ctx context.Context, id int64, item, file, listener string) (services.FileBody, error)
}

// AudioPutter sends one file to a Yoto upload slot from this server.
type AudioPutter interface {
	PutAudio(ctx context.Context, slot yoto.UploadSlot, f yoto.AudioFile) error
}

// CopyStore keeps where each copied piece came from.
type CopyStore interface {
	SaveCopied(ctx context.Context, c Copied) error
	// CopiedPiece is a piece copied before with the same tag and loudness, if any.
	CopiedPiece(ctx context.Context, key CopyKey) (Copied, bool, error)
}

// CopyKey names a piece copied before: a piece of a title with a tag, sent at a loudness.
type CopyKey struct {
	Service  int64
	Item     string
	Piece    string
	ETag     string
	Loudnorm bool
}

// Copied is one piece that reached Yoto: its reference and where it came from. Start and
// End are on the title's timeline, in seconds.
type Copied struct {
	Service  int64
	Item     string
	Piece    string
	ETag     string
	Title    string
	Parts    []int
	Start    float64
	End      float64
	Audio    builder.AudioRef
	CopiedAt time.Time
}

// CopyRequest starts copying a title: which service and title, the layout and, for chunks,
// the target length, the loudness choice, and the pieces wanted (all of them when empty).
// A request with Media makes the pieces from that kept file instead, played at Tempo
// hundredths of its recorded speed; it then names no service or title.
type CopyRequest struct {
	Service  int64
	Item     string
	Media    int64
	Tempo    int
	Layout   string
	Target   int
	Loudnorm bool
	Pieces   []string
}

// CopyJob is what the page sees of one title being copied.
type CopyJob struct {
	ID      string
	Service int64
	Item    string
	Media   int64
	Pieces  []CopyPiece
}

// CopyPiece is one piece of a job, in the title's order. From and To are where the piece
// really starts and ends on the title's timeline, once it is made: a cut moves to a pause.
type CopyPiece struct {
	ID     string
	Number int
	Title  string
	State  string
	Audio  *builder.AudioRef
	Error  string
	From   float64
	To     float64
}

// Plan is a title's pieces for a layout, as the page lays them onto card chapters and
// tracks.
type Plan struct {
	Layout string
	Pieces []audiocut.Piece
}
