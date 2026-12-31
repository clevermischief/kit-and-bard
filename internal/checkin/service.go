package checkin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"kitandbard/internal/reqid"
)

const (
	defaultInterval      = 7 * 24 * time.Hour
	defaultRetryCooldown = 24 * time.Hour
	defaultMaxJitter     = 6 * time.Hour
	defaultHTTPTimeout   = 10 * time.Second
	optOutTimeout        = 5 * time.Second
)

// Record is the persisted state owned by the foundation SQLite store.
type Record struct {
	Enabled         bool
	InstallID       string
	LastSentAt      int64
	LastStatus      string
	LastPayloadJSON string
}

// Store reads and writes the singleton check-in record.
type Store interface {
	Load(ctx context.Context) (Record, error)
	Save(ctx context.Context, record Record) error
}

// Status is returned to the Settings UI and Setup Wizard so parents can inspect
// the exact payload that will be sent and the exact payload that was last sent.
type Status struct {
	Enabled            bool   `json:"enabled"`
	EndpointConfigured bool   `json:"endpoint_configured"`
	LastSentAt         int64  `json:"last_sent_at"`
	LastStatus         string `json:"last_status"`
	LastPayloadJSON    string `json:"last_payload_json"`
	PreviewJSON        string `json:"preview_json"`
	WorkerURL          string `json:"worker_url"`
}

// Options configures a check-in Service.
type Options struct {
	Store         Store
	Endpoint      string
	Version       string
	Modules       map[string]string
	Arch          string
	OriginMode    string
	Client        *http.Client
	Now           func() time.Time
	Random        io.Reader
	Logger        *slog.Logger
	Interval      time.Duration
	RetryCooldown time.Duration
	MaxJitter     time.Duration
}

// Service manages the opt-in anonymous weekly check-in lifecycle.
// While disabled, it never opens any network connection.
type Service struct {
	store         Store
	endpoint      string
	version       string
	modules       map[string]string
	arch          string
	originMode    string
	client        *http.Client
	now           func() time.Time
	random        io.Reader
	logger        *slog.Logger
	interval      time.Duration
	retryCooldown time.Duration
	maxJitter     time.Duration

	mu   sync.Mutex
	wake chan struct{}
}

// New constructs a check-in Service. An empty Endpoint disables outbound sends cleanly.
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("checkin store is required")
	}
	endpoint, err := validateEndpoint(opts.Endpoint)
	if err != nil {
		return nil, err
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{
			Timeout: defaultHTTPTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	rnd := opts.Random
	if rnd == nil {
		rnd = rand.Reader
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = defaultInterval
	}
	cooldown := opts.RetryCooldown
	if cooldown <= 0 {
		cooldown = defaultRetryCooldown
	}
	maxJitter := opts.MaxJitter
	if maxJitter < 0 {
		maxJitter = 0
	}
	mods := make(map[string]string, len(opts.Modules))
	for k, v := range opts.Modules {
		mods[k] = v
	}
	return &Service{
		store:         opts.Store,
		endpoint:      endpoint,
		version:       opts.Version,
		modules:       mods,
		arch:          opts.Arch,
		originMode:    opts.OriginMode,
		client:        client,
		now:           nowFn,
		random:        rnd,
		logger:        logger,
		interval:      interval,
		retryCooldown: cooldown,
		maxJitter:     maxJitter,
		wake:          make(chan struct{}, 1),
	}, nil
}

// DefaultMaxJitter returns the production schedule jitter ceiling.
func DefaultMaxJitter() time.Duration { return defaultMaxJitter }

func validateEndpoint(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return "", errors.New("CHECKIN_URL must be empty or a valid HTTP(S) URL")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// Status returns the current check-in state and exact verbatim JSON preview.
func (s *Service) Status(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.store.Load(ctx)
	if err != nil {
		return Status{}, err
	}
	return s.statusFromRecord(rec)
}

func (s *Service) statusFromRecord(rec Record) (Status, error) {
	previewID := PreviewInstallIDPlaceholder
	if rec.Enabled && rec.InstallID != "" {
		previewID = rec.InstallID
	}
	rawPreview, err := MarshalPayload(BuildPayload(previewID, s.version, s.modules, s.arch, s.originMode))
	if err != nil {
		return Status{}, err
	}
	return Status{
		Enabled:            rec.Enabled,
		EndpointConfigured: s.endpoint != "",
		LastSentAt:         rec.LastSentAt,
		LastStatus:         rec.LastStatus,
		LastPayloadJSON:    rec.LastPayloadJSON,
		PreviewJSON:        string(rawPreview),
		WorkerURL:          WorkerRepoURL,
	}, nil
}

// SetEnabled toggles the weekly check-in on or off.
// Enabling generates a fresh random UUIDv4 and wakes the background worker.
// Disabling clears local state immediately and sends one best-effort DELETE.
func (s *Service) SetEnabled(ctx context.Context, enabled bool) (Status, error) {
	if enabled {
		return s.enable(ctx)
	}
	return s.disable(ctx)
}

func (s *Service) enable(ctx context.Context) (Status, error) {
	s.mu.Lock()
	rec, err := s.store.Load(ctx)
	if err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	if !rec.Enabled || rec.InstallID == "" {
		id, genErr := NewInstallID(s.random)
		if genErr != nil {
			s.mu.Unlock()
			return Status{}, genErr
		}
		rec = Record{Enabled: true, InstallID: id}
		if err := s.store.Save(ctx, rec); err != nil {
			s.mu.Unlock()
			return Status{}, err
		}
	}
	status, stErr := s.statusFromRecord(rec)
	s.mu.Unlock()
	s.signalWake()
	return status, stErr
}

func (s *Service) disable(ctx context.Context) (Status, error) {
	s.mu.Lock()
	rec, err := s.store.Load(ctx)
	if err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	oldID := rec.InstallID
	cleared := Record{}
	if err := s.store.Save(ctx, cleared); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	status, stErr := s.statusFromRecord(cleared)
	s.mu.Unlock()
	if oldID != "" && s.endpoint != "" {
		if !s.sendOptOut(ctx, oldID) {
			status.LastStatus = "delete_unconfirmed"
		}
	}
	return status, stErr
}

// Run executes the weekly check-in loop until ctx is cancelled.
// While disabled, it makes zero outbound HTTP requests.
func (s *Service) Run(ctx context.Context) {
	for {
		delay := s.step(ctx)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// SendIfDue checks whether a check-in is enabled and due, sending at most one request.
func (s *Service) SendIfDue(ctx context.Context) (sent bool, err error) {
	jobCtx := reqid.Job(ctx, "checkin")
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, err := s.store.Load(jobCtx)
	if err != nil {
		return false, err
	}
	if !rec.Enabled || rec.InstallID == "" || s.endpoint == "" {
		return false, nil
	}
	now := s.now()
	if rec.LastSentAt > 0 && now.Sub(time.Unix(rec.LastSentAt, 0)) < s.interval {
		return false, nil
	}
	body, err := MarshalPayload(BuildPayload(rec.InstallID, s.version, s.modules, s.arch, s.originMode))
	if err != nil {
		return false, err
	}
	sendErr := s.postPayload(jobCtx, body)
	if sendErr != nil {
		rec.LastStatus = "error"
		_ = s.store.Save(jobCtx, rec)
		s.logger.WarnContext(jobCtx, "weekly check-in failed")
		return true, sendErr
	}
	rec.LastSentAt = now.Unix()
	rec.LastStatus = "ok"
	rec.LastPayloadJSON = string(body)
	if err := s.store.Save(jobCtx, rec); err != nil {
		return true, err
	}
	s.logger.InfoContext(jobCtx, "weekly check-in sent")
	return true, nil
}

func (s *Service) step(ctx context.Context) time.Duration {
	if ctx.Err() != nil {
		return s.interval
	}
	sent, err := s.SendIfDue(ctx)
	if err != nil {
		return s.retryCooldown + s.jitter()
	}
	if sent {
		return s.interval + s.jitter()
	}
	s.mu.Lock()
	rec, loadErr := s.store.Load(ctx)
	s.mu.Unlock()
	if loadErr != nil || !rec.Enabled || rec.LastSentAt <= 0 {
		return s.interval
	}
	remaining := time.Until(time.Unix(rec.LastSentAt, 0).Add(s.interval))
	if s.now != nil {
		remaining = time.Unix(rec.LastSentAt, 0).Add(s.interval).Sub(s.now())
	}
	if remaining < time.Second {
		remaining = time.Second
	}
	return remaining + s.jitter()
}

func (s *Service) postPayload(ctx context.Context, body []byte) error {
	reqCtx, cancel := context.WithTimeout(ctx, defaultHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "")
	resp, err := s.client.Do(req)
	if err != nil {
		return errors.New("checkin request failed")
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("checkin endpoint rejected request")
	}
	return nil
}

func (s *Service) sendOptOut(ctx context.Context, installID string) bool {
	reqCtx, cancel := context.WithTimeout(ctx, optOutTimeout)
	defer cancel()
	target := s.endpoint + "/" + url.PathEscape(installID)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodDelete, target, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "")
	resp, err := s.client.Do(req)
	if err != nil {
		s.logger.DebugContext(ctx, "weekly check-in opt-out delete failed")
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK
}

func (s *Service) signalWake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) jitter() time.Duration {
	if s.maxJitter <= 0 {
		return 0
	}
	var raw [8]byte
	if _, err := io.ReadFull(s.random, raw[:]); err != nil {
		return 0
	}
	return time.Duration(binary.BigEndian.Uint64(raw[:]) % uint64(s.maxJitter))
}
