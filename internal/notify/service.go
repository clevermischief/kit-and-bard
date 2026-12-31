package notify

import (
	"context"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"io"
	"kitandbard/internal/reqid"
	"kitandbard/internal/zone"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"kitandbard/internal/i18n"
)

// additionalData binds sealed channel secrets to this format, apart from the account vault.
const additionalData = "kitandbard/default/notify-channel"

// ChannelReader reads stored channels.
type ChannelReader interface {
	NotifyChannels(context.Context) ([]Stored, error)
	NotifyChannel(context.Context, int64) (Stored, error)
}

// ChannelWriter changes channels and records deliveries.
type ChannelWriter interface {
	CreateNotifyChannel(context.Context, Stored) (int64, error)
	UpdateNotifyChannel(context.Context, Stored) error
	DeleteNotifyChannel(context.Context, int64) error
	RecordNotifyDelivery(ctx context.Context, id int64, status string, at int64) error
}

// SettingStore keeps the household settings row.
type SettingStore interface {
	Setting(context.Context, string) (json.RawMessage, bool, error)
	PutSetting(context.Context, string, json.RawMessage) error
}

// Repository stores channels and the settings row.
type Repository interface {
	ChannelReader
	ChannelWriter
	SettingStore
}

// Options wires storage, the guarded client, the master-key cipher and the clock.
type Options struct {
	Repository Repository
	Client     *http.Client
	Key        cipher.AEAD
	Random     io.Reader
	Now        func() time.Time
	Logger     *slog.Logger
	// Text is the server message table; alerts are written from it, never inline (i18n).
	Text *i18n.Catalog
	// History reads the battery log for the morning check; nil falls back to live state.
	History BatteryHistory
	// Pusher sends Web Push; nil when the instance is not on https.
	Pusher *Pusher
	// RetryDelays are the waits before each retry of a failed delivery; nil means 30s, 2m.
	RetryDelays []time.Duration
}

func (Options) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// Service sends alerts from its Run goroutine. Quiet hours hold the latest message per
// key until they end; nothing held survives a restart.
type Service struct {
	opts       Options
	text       *i18n.Catalog
	mu         sync.Mutex
	settings   Settings
	held       map[string]Message
	battery    batteryWatch
	levels     levelsSent
	streams    map[string]time.Time // routine stream alerts sent, for StreamDown's dedupe
	queue      chan Message
	slots      chan struct{}
	deliveries sync.WaitGroup
}

func New(ctx context.Context, opts Options) (*Service, error) {
	if opts.Repository == nil || opts.Client == nil || opts.Key == nil || opts.Random == nil || opts.Now == nil || opts.Logger == nil || opts.Text == nil {
		return nil, errors.New("notifications need storage, a client, a key, randomness, a clock, a logger and messages")
	}
	if opts.RetryDelays == nil {
		opts.RetryDelays = []time.Duration{30 * time.Second, 2 * time.Minute}
	}
	s := &Service{opts: opts, text: opts.Text, settings: DefaultSettings(), held: map[string]Message{}, battery: newBatteryWatch(),
		streams: map[string]time.Time{}, queue: make(chan Message, 32), slots: make(chan struct{}, 4)}
	if err := s.load(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// load reads the saved settings and the battery levels already alerted. It starts from the
// defaults, so a row saved before a field existed (levels) gets that field's default.
func (s *Service) load(ctx context.Context) error {
	raw, found, err := s.opts.Repository.Setting(ctx, SettingsKey)
	if err != nil {
		return err
	}
	saved := DefaultSettings()
	if found && json.Unmarshal(raw, &saved) == nil && saved.Validate() == nil {
		s.settings = saved
	}
	s.levels = levelsSent{}
	if raw, found, err = s.opts.Repository.Setting(ctx, LevelsKey); err != nil {
		return err
	}
	if found && json.Unmarshal(raw, &s.levels) != nil {
		s.levels = levelsSent{}
	}
	return nil
}

// PushKey is the browser's applicationServerKey, or "" when Web Push is unavailable
// because the instance is not on https.
func (s *Service) PushKey() string {
	if s.opts.Pusher == nil {
		return ""
	}
	return s.opts.Pusher.PublicKey()
}

func (s *Service) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

func (s *Service) Configure(ctx context.Context, settings Settings) (Settings, error) {
	if err := settings.Validate(); err != nil {
		return Settings{}, err
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		return Settings{}, err
	}
	if err := s.opts.Repository.PutSetting(ctx, SettingsKey, raw); err != nil {
		return Settings{}, err
	}
	s.mu.Lock()
	s.settings = settings
	s.mu.Unlock()
	return settings, nil
}

// Notify queues an alert without blocking; a full queue drops it with a warning.
func (s *Service) Notify(msg Message) {
	select {
	case s.queue <- msg:
	default:
		s.opts.Logger.Warn("notification queue full; alert dropped", "event", msg.Event)
	}
}

// Run delivers queued alerts, releases held ones after quiet hours and runs the battery
// schedule. It waits for in-flight deliveries before returning.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	defer s.deliveries.Wait()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-s.queue:
			s.dispatch(reqid.Job(ctx, "notification"), msg)
		case <-ticker.C:
			s.Tick(reqid.Job(ctx, "alerts"))
		}
	}
}

// Tick runs one scheduling step: battery alerts that are due, then any held alerts once
// quiet hours have ended.
func (s *Service) Tick(ctx context.Context) {
	now := s.opts.Now()
	s.mu.Lock()
	cfg := s.settings.Battery
	due, morningDue := s.battery.due(now, cfg, s.text)
	var state morningState
	if morningDue {
		state = s.battery.takeMorning()
	}
	players := sortedPlayers(s.battery.players)
	var release []Message
	if !zone.QuietHour(now.Hour(), s.settings.QuietStart, s.settings.QuietEnd) {
		for _, msg := range s.held {
			release = append(release, msg)
		}
		clear(s.held)
	}
	s.mu.Unlock()
	if cfg.Enabled {
		due = append(due, s.checkLevels(ctx, players, cfg.Levels)...)
	}
	if morningDue {
		if msg, ok := s.morning(ctx, now, cfg, state); ok {
			due = append(due, msg)
		}
	}
	slices.SortFunc(release, func(a, b Message) int { return strings.Compare(a.Key, b.Key) })
	for _, msg := range append(due, release...) {
		s.dispatch(ctx, msg)
	}
}

func (s *Service) dispatch(ctx context.Context, msg Message) {
	now := s.opts.Now()
	s.mu.Lock()
	if zone.QuietHour(now.Hour(), s.settings.QuietStart, s.settings.QuietEnd) {
		s.held[msg.Key] = msg
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	channels, err := s.opts.Repository.NotifyChannels(ctx)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "notification channels unavailable; alert dropped", "event", msg.Event)
		return
	}
	for _, channel := range channels {
		if !channel.Enabled || !slices.Contains(channel.Events, msg.Event) {
			continue
		}
		select {
		case s.slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		s.deliveries.Go(func() {
			defer func() { <-s.slots }()
			s.deliver(ctx, channel, msg)
		})
	}
}

// deliver retries transient failures, then records the final status on the channel.
func (s *Service) deliver(ctx context.Context, channel Stored, msg Message) {
	secret, err := s.unseal(channel.Sealed)
	status := StatusInvalid
	if err == nil {
		retry := false
		for attempt := 0; ; attempt++ {
			status, retry = s.send(ctx, channel.Kind, secret, msg)
			if !retry || attempt >= len(s.opts.RetryDelays) || !wait(ctx, s.opts.RetryDelays[attempt]) {
				break
			}
		}
	}
	if status == StatusGone {
		s.forget(ctx, channel.ID)
		return
	}
	if status != StatusSent {
		s.opts.Logger.WarnContext(ctx, "notification not delivered", "channel", channel.ID, "status", status)
	}
	s.record(ctx, channel.ID, status)
}

func (s *Service) record(ctx context.Context, id int64, status string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.opts.Repository.RecordNotifyDelivery(ctx, id, status, s.opts.Now().UnixMilli()); err != nil {
		s.opts.Logger.WarnContext(ctx, "notification delivery status not saved", "channel", id)
	}
}

// forget removes a browser whose push subscription ended; turning notifications on
// again in that browser makes a new channel.
func (s *Service) forget(ctx context.Context, id int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.opts.Repository.DeleteNotifyChannel(ctx, id); err != nil && !errors.Is(err, ErrNotFound) {
		s.opts.Logger.WarnContext(ctx, "ended push subscription not removed", "channel", id)
		return
	}
	s.opts.Logger.InfoContext(ctx, "push subscription ended; channel removed", "channel", id)
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// ObservePlayers takes the complete published fleet for the battery schedule.
func (s *Service) ObservePlayers(players []PlayerBattery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.battery.observe(players)
}
