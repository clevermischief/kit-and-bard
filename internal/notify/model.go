// Package notify sends household alerts to channels the self-hoster already runs:
// ntfy, a JSON webhook (Home Assistant, Node-RED, n8n) or an Apprise API server, which
// reaches many more services; and Web Push to the browsers that turn it on. Each
// kind is one HTTP POST. Addresses and tokens are sealed
// with the master key and never shown back; alerts never carry a credential or listening
// history.
package notify

import (
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
)

// Kinds of channel.
const (
	KindNtfy    = "ntfy"
	KindWebhook = "webhook"
	KindApprise = "apprise"
	KindWebPush = "webpush"
)

// Events a channel can subscribe to.
const (
	EventBatteryEvening = "battery_evening" // players to charge before bed
	EventBatteryMorning = "battery_morning" // players that were not charged overnight
	EventBatteryLevel   = "battery_level"   // a player fell to a level the household chose
	EventSystem         = "system"          // Status page outage and recovery
	EventRoutineStream  = "routine_stream"  // a routine's stream did not answer
	EventReview         = "review_ready"    // last week or month can be looked at in review
	eventTest           = "test"
)

// SettingsKey is the household settings row for quiet hours and battery alerts.
const SettingsKey = "notifications"

// MaxChannels bounds the channel list and the work of one alert.
const MaxChannels = 10

var (
	ErrInvalid  = errors.New("invalid notification settings")
	ErrNotFound = errors.New("notification channel not found")
	ErrConflict = errors.New("notification channel changed")
	ErrTooMany  = errors.New("too many notification channels")
)

// Events lists every subscribable event, in display order.
func Events() []string {
	return []string{EventBatteryLevel, EventBatteryEvening, EventBatteryMorning, EventSystem, EventRoutineStream, EventReview}
}

// Channel is what the dashboard sees: never the address or token, only the host.
type Channel struct {
	ID         int64    `json:"id"`
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Enabled    bool     `json:"enabled"`
	Events     []string `json:"events"`
	Host       string   `json:"host"`
	HasToken   bool     `json:"has_token"`
	EndpointID string   `json:"endpoint_id"` // Web Push only: lets a browser find its own channel
	Revision   int64    `json:"revision"`
	LastStatus string   `json:"last_status"`
	LastAt     int64    `json:"last_at"`
}

// Stored is a channel row with its sealed secret.
type Stored struct {
	Channel
	Sealed []byte
}

// Secret is a channel's address and optional bearer token, or a browser's push
// subscription: its endpoint and keys.
type Secret struct {
	URL   string    `json:"url"`
	Token string    `json:"token,omitempty"`
	Push  *PushKeys `json:"push,omitempty"`
}

func (Secret) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Input creates or changes a channel. On a change, an empty URL keeps the saved address
// and token; ClearToken removes the token while keeping the address. A Web Push channel
// takes its subscription's endpoint as URL and its keys; it has no token.
type Input struct {
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Enabled    bool      `json:"enabled"`
	Events     []string  `json:"events"`
	URL        string    `json:"url"`
	Token      string    `json:"token"`
	ClearToken bool      `json:"clear_token"`
	Keys       *PushKeys `json:"keys"`
	Revision   int64     `json:"revision"`
}

func (Input) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

func (in Input) validate(creating bool) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 60 || len(in.Token) > 512 || len(in.Events) > len(Events()) {
		return ErrInvalid
	}
	if !in.validKind() || !validEvents(in.Events) {
		return ErrInvalid
	}
	if in.Kind == KindWebPush && (creating || in.URL != "") {
		return validPush(strings.TrimSpace(in.URL), in.Keys)
	}
	if creating || in.URL != "" {
		if _, err := endpoint(in.Kind, in.URL); err != nil {
			return err
		}
	}
	return nil
}

// validKind accepts the four kinds; a token belongs to an address, keys to a subscription.
func (in Input) validKind() bool {
	switch in.Kind {
	case KindNtfy, KindWebhook, KindApprise:
		return in.Keys == nil
	case KindWebPush:
		return in.Token == "" && !in.ClearToken
	default:
		return false
	}
}

func validEvents(events []string) bool {
	for index, event := range events {
		if !slices.Contains(Events(), event) || slices.Contains(events[:index], event) {
			return false
		}
	}
	return true
}

// endpoint checks an address: http or https, a host, no fragment, and for ntfy a topic.
func endpoint(kind, raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 2048 || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.Fragment != "" {
		return nil, ErrInvalid
	}
	if kind == KindNtfy && strings.Trim(u.Path, "/") == "" || kind == KindWebPush && u.Scheme != "https" {
		return nil, ErrInvalid
	}
	return u, nil
}

// Settings holds quiet hours and the battery alert schedule. Hours and minutes use the
// household timezone, like the Status page.
type Settings struct {
	QuietStart int     `json:"quiet_start"` // hour 0-23; equal start and end means no quiet hours
	QuietEnd   int     `json:"quiet_end"`
	Battery    Battery `json:"battery"`
}

// Battery is the charging nudge: an evening list of players at or below the threshold
// that are not charging, and a morning list of those that were not charged overnight; and
// the household's own alert levels.
type Battery struct {
	Enabled   bool  `json:"enabled"`
	Threshold int   `json:"threshold"` // percent, 5-95
	Evening   int   `json:"evening"`   // minutes after midnight
	Morning   int   `json:"morning"`
	Levels    []int `json:"levels"` // percent, 1-99, distinct, at most MaxLevels; empty sends none
}

// DefaultSettings is used until the household saves its own.
func DefaultSettings() Settings {
	return Settings{QuietStart: 21, QuietEnd: 7, Battery: Battery{Enabled: true, Threshold: 30, Evening: 19 * 60, Morning: 7 * 60, Levels: []int{25, 10, 5}}}
}

func (s Settings) Validate() error {
	b := s.Battery
	if s.QuietStart < 0 || s.QuietStart > 23 || s.QuietEnd < 0 || s.QuietEnd > 23 || b.Threshold < 5 || b.Threshold > 95 ||
		b.Evening < 0 || b.Evening >= 24*60 || b.Morning < 0 || b.Morning >= 24*60 || b.Evening == b.Morning || !validLevels(b.Levels) {
		return ErrInvalid
	}
	return nil
}

// Message is one alert. Key groups repeats: a held message replaces an older one with
// the same key, so quiet hours release only the latest.
type Message struct {
	Event    string
	Key      string
	Title    string
	Body     string
	Priority int // 1 (min) to 5 (urgent), ntfy's scale
}
