// Package commandlog keeps the household's command log: every command Kit & Bard
// sent to a player, or refused for an API key, with where it came from. Kit & Bard is not
// the arbiter of commands; it passes them on and records them. The log never names a child,
// keeps a stream by its host only and records a client address only for API keys.
package commandlog

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"kitandbard/internal/actor"
)

// Kinds of source.
const (
	KindKey     = "key"     // an API key that is not a jukebox
	KindJukebox = "jukebox" // a jukebox key and its page
	KindRoutine = "routine"
	KindWeb     = "web"    // Kit & Bard's own pages: the administrator, or anyone in no-login mode
	KindSystem  = "system" // Kit & Bard itself, such as a stream time limit
)

// Bounds of what is kept.
const (
	maxName   = 80
	maxVia    = 40
	maxAction = 32
	maxResult = 64
	PageSize  = 100
)

// CommandSource is where a command came from. Name is the key's, jukebox's or routine's name, or
// the administrator's username; empty for the web in no-login mode. Via names the page or
// route as a stable code the web app turns into words. ClientIP is set for API keys only.
type CommandSource struct {
	Kind     string `json:"kind"`
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Via      string `json:"via"`
	ClientIP string `json:"client_ip"`
}

// CommandDetail is what the command carried, without secrets: a stream is kept by its host.
type CommandDetail struct {
	CardID     string   `json:"card_id,omitempty"`
	ChapterKey string   `json:"chapter_key,omitempty"`
	Level      *int64   `json:"level,omitempty"`
	Seconds    *int64   `json:"seconds,omitempty"`
	Rate       *float64 `json:"rate,omitempty"` // a speed sent to a connected service's session
	StreamHost string   `json:"stream_host,omitempty"`
	Setting    string   `json:"setting,omitempty"` // which player setting a setting write changed
}

// CommandEntry is one line of the log.
type CommandEntry struct {
	ID         int64         `json:"id"`
	At         int64         `json:"at"`
	PlayerID   string        `json:"player_id"`
	PlayerName string        `json:"player_name"`
	Action     string        `json:"action"`
	Detail     CommandDetail `json:"detail"`
	Source     CommandSource `json:"source"`
	Result     string        `json:"result"`
}

// Filter narrows a page of the log. Before is the ID to page back from; 0 starts at the newest.
type Filter struct {
	PlayerID string
	Kind     string
	SourceID int64
	Before   int64
	Limit    int
}

// Store keeps the log.
type Store interface {
	AddCommand(ctx context.Context, e CommandEntry) error
	Commands(ctx context.Context, f Filter) ([]CommandEntry, error)
	PruneCommands(ctx context.Context, before int64) error
}

type sourceKey struct{}

// WithSource marks a context with where its commands come from.
func WithSource(ctx context.Context, s CommandSource) context.Context {
	return context.WithValue(ctx, sourceKey{}, s)
}

// SourceFrom is the context's source. A command with none is Kit & Bard's own.
func SourceFrom(ctx context.Context) CommandSource {
	if s, ok := ctx.Value(sourceKey{}).(CommandSource); ok && s.Kind != "" {
		return s
	}
	return CommandSource{Kind: KindSystem}
}

// Log records entries. Names gives a player's name at that moment.
type Log struct {
	store Store
	now   func() time.Time
	names func(string) string
}

func New(store Store, now func() time.Time, names func(string) string) (*Log, error) {
	if store == nil || now == nil || names == nil {
		return nil, errors.New("the command log needs a store, a clock and player names")
	}
	return &Log{store: store, now: now, names: names}, nil
}

// Record adds one entry with the context's source.
func (l *Log) Record(ctx context.Context, playerID, action string, d CommandDetail, result string) error {
	if l == nil {
		return nil
	}
	e := CommandEntry{At: l.now().UnixMilli(), PlayerID: clip(playerID, 128), PlayerName: clip(l.names(playerID), maxName),
		Action: clip(action, maxAction), Detail: d, Source: clean(SourceFrom(ctx)), Result: clip(result, maxResult)}
	if e.Action == "" {
		e.Action = "unknown"
	}
	if e.Result == "" {
		e.Result = "sent"
	}
	return l.store.AddCommand(context.WithoutCancel(ctx), e)
}

// Page is a page of the log, newest first.
func (l *Log) Page(ctx context.Context, f Filter) ([]CommandEntry, error) {
	if f.Limit <= 0 || f.Limit > PageSize {
		f.Limit = PageSize
	}
	return l.store.Commands(ctx, f)
}

// Prune drops entries older than a time, as History retention does.
func (l *Log) Prune(ctx context.Context, before time.Time) error {
	return l.store.PruneCommands(ctx, before.UnixMilli())
}

func clean(s CommandSource) CommandSource {
	s.Name, s.Via = clip(s.Name, maxName), clip(s.Via, maxVia)
	if s.Kind != KindKey && s.Kind != KindJukebox {
		s.ClientIP = ""
	}
	s.ClientIP = clip(s.ClientIP, 45)
	return s
}

func clip(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// StreamHost is the host of a stream address, never its path: an address can work as a key.
func StreamHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return clip(u.Hostname(), 253)
}

// DetailOf is what a player command carried.
func DetailOf(r actor.ControlRequest) CommandDetail {
	d := CommandDetail{Level: r.Level, Seconds: r.Seconds}
	if r.Start != nil {
		d.CardID, d.ChapterKey = r.Start.CardID, r.Start.ChapterKey
	}
	return d
}

// Result names the outcome of a send.
func Result(err error) string {
	switch {
	case err == nil:
		return "sent"
	case errors.Is(err, actor.ErrControlUncertain):
		return "no_answer"
	case errors.Is(err, actor.ErrControlChanged):
		return "player_changed"
	case errors.Is(err, actor.ErrControlBusy):
		return "busy"
	case errors.Is(err, actor.ErrControlUnavailable):
		return "unavailable"
	case errors.Is(err, actor.ErrControlInvalid):
		return "invalid"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "timed_out"
	}
	return "failed"
}

// Commander sends player commands through next and records each one.
type Commander struct {
	Next func(context.Context, string, actor.ControlRequest) error
	Log  *Log
}

func (c Commander) Command(ctx context.Context, id string, request actor.ControlRequest) error {
	err := c.Next(ctx, id, request)
	_ = c.Log.Record(ctx, id, request.Action, DetailOf(request), Result(err))
	return err
}
