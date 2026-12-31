// Package listenreport tells a connected service when a card copied from it was heard,
// so the service can keep its own stats, positions and yearly summaries. It follows
// Activity, not the card: the player's own reports give each stretch of playing, Who
// listened gives the listener, and the parent's settings for the service map household
// profiles to the service's listeners. Reports go only to the household's own service, at
// the parent's choice, and nothing is pooled. A report cannot be taken back, so a
// later correction in Who listened is not sent again.
package listenreport

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/services"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

const (
	// keepFor is how long a report the service cannot take now is retried.
	keepFor = 30 * 24 * time.Hour
	// settle is how long a stretch waits before it is reported, so its Activity entries and
	// a jukebox child's claim are saved first.
	settle = 30 * time.Second
	// segment is how long a stretch runs before part of it is reported anyway.
	segment = 5 * time.Minute
	// maxPending bounds the stretches waiting to be reported.
	maxPending = 2048
	// sendBatch is how many queued reports one round sends.
	sendBatch = 20
	// keepTrying is how long a stretch waits for its card's body to be readable.
	keepTrying = time.Hour
)

// Why a stretch of a copied card was not reported, as the log names it: never a name, a
// title or a card.
const (
	dropUnreadable    = "card_unreadable" // the card's saved body could not be read for an hour
	dropReportsOff    = "reports_off"     // the service's Report listening is off
	dropOfflineOff    = "offline_off"     // an inferred stretch, with Count chapters heard while offline off
	dropNotOnTimeline = "not_on_timeline" // nothing heard, or an inferred stretch that could not have played
	dropNobodyKnown   = "nobody_known"    // Who listened says Nobody we know
	dropNoListener    = "no_listener"     // no one matched and no default listener
)

// errUnreadable is a card whose saved body could not be read now.
var errUnreadable = errors.New("card body unreadable")

// ErrInvalid is settings this package does not take.
var ErrInvalid = errors.New("invalid listening report settings")

// Settings is the parent's choice for one connected service. Who maps a household listener
// profile to one of the service's listener ids. Default is the service's listener for a play
// with no one known, or "" for Don't report. Offline is Count chapters heard while offline.
type Settings struct {
	Connection int64
	Enabled    bool
	Who        map[int64]string
	Default    string
	Offline    bool
}

// Queued is a report waiting for its service.
type Queued struct {
	Connection int64
	Item       string
	Report     services.ListeningReport
	Created    time.Time
}

// Store keeps the settings and the queue (studio.db).
type Store interface {
	ReportSettings(ctx context.Context) ([]Settings, error)
	SaveReportSettings(ctx context.Context, s Settings, now time.Time) error
	QueueReports(ctx context.Context, reports []Queued, now time.Time) error
	DueReports(ctx context.Context, now time.Time, limit int) ([]Queued, error)
	ReportQueue
}

// ReportQueue changes queued reports.
type ReportQueue interface {
	DelayReport(ctx context.Context, id string, next time.Time) error
	DeleteReport(ctx context.Context, id string) error
	PruneReports(ctx context.Context, before time.Time) error
}

// Copies says where a copied track came from (studio.db), and which reference an own
// card's track holds as Studio knows the card: the body it pushed or its index of own cards.
type Copies interface {
	CopiedByAudio(ctx context.Context, sha256 string) (studio.Copied, bool, error)
	CopiedOfTitle(ctx context.Context, service int64, item string) ([]studio.Copied, error)
	CardTrackAudio(ctx context.Context, card, chapter, track string) (string, bool, error)
}

// Cards reads a household card's saved body.
type Cards interface {
	Sources(ctx context.Context, card string) (yoto.CardSources, error)
}

// Activity is what Who listened is made of: the entries, the saved answers (a parent's or a
// jukebox child's) and the profiles with their linked players.
type Activity interface {
	HistoryReport(ctx context.Context, f history.Filter) ([]history.Entry, error)
	HeardBetween(ctx context.Context, from, to time.Time) ([]listeners.Heard, error)
	Overview(ctx context.Context) (listeners.Overview, error)
}

// Sender sends one report to a connected service.
type Sender interface {
	ReportListening(ctx context.Context, id int64, item string, r services.ListeningReport) error
}

// Options wires the reporter.
type Options struct {
	Store    Store
	Copies   Copies
	Cards    Cards
	Activity Activity
	Sender   Sender
	Now      func() time.Time
	Logger   interface {
		Info(msg string, args ...any)
		Warn(msg string, args ...any)
	}
}

// Valid checks settings as the parent sends them: service listener ids of the contract and
// household profile ids above zero.
func (s Settings) Valid() bool {
	if s.Connection < 1 || len(s.Who) > listeners.MaxProfiles || (s.Default != "" && !services.ValidID(s.Default)) {
		return false
	}
	for profile, listener := range s.Who {
		if profile < 1 || !services.ValidID(listener) {
			return false
		}
	}
	return true
}
