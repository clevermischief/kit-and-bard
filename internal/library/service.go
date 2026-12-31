// Package library owns the household's cached library and serialized sync.
package library

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"kitandbard/internal/yoto"
)

type Snapshot struct {
	Cards             []yoto.LibraryCard        `json:"cards"`
	SyncedAt          int64                     `json:"synced_at"`
	Memberships       []GiftRef                 `json:"-"`
	EmbargoPolicy     EmbargoPolicy             `json:"-"`
	Gifts             map[string]GiftMembership `json:"-"`
	QuarantineEnabled bool                      `json:"-"`
	Held              []QuarantinedCard         `json:"-"`
	Additions         []LibraryAddition         `json:"-"`
}

type Repository interface {
	LoadLibrary(context.Context) (Snapshot, error)
	SaveLibrary(context.Context, Snapshot) error
}

type Options struct {
	AfterSync      func()
	Annotations    AnnotationStore
	Repository     Repository
	Fetch          func(context.Context) ([]yoto.LibraryCard, error)
	FetchDetail    func(context.Context, string) (yoto.CardDetail, error)
	LoadDetail     func(context.Context, string, int64) (yoto.CardDetail, bool, error)
	SaveDetail     func(context.Context, string, int64, yoto.CardDetail) error
	LoadContents   func(context.Context, int64) (ContentIndex, error)
	Artwork        Artwork
	Ready          func(context.Context) bool
	AccountVersion func() uint64
	Now            func() time.Time
	Quarantine     QuarantineStore
	Embargo        EmbargoStore
}

var ErrBusy = errors.New("library synchronization already running")
var ErrCooldown = errors.New("library synchronization cooling down")
var ErrAccountChanged = errors.New("account changed during library synchronization")

type Service struct {
	opts             Options
	giftPlays        giftObservations
	giftView         chan struct{}
	nextExpiry       atomic.Int64
	hidden           atomic.Pointer[map[string]bool]
	operation        chan struct{}
	lastAttempt      time.Time // Protected by operation, including reads.
	version          atomic.Uint64
	detailMu         sync.Mutex
	details          map[string]detailEntry
	detailGeneration uint64
	wake             chan struct{}
	progress         WarmStatus
	streams          map[string][]StreamRef // Card ID to its stream tracks; protected by detailMu.
}

func New(opts Options) (*Service, error) {
	if opts.Repository == nil || opts.Fetch == nil || opts.AccountVersion == nil || opts.Now == nil {
		return nil, errors.New("library dependencies are required")
	}
	s := &Service{opts: opts, operation: make(chan struct{}, 1), details: make(map[string]detailEntry), streams: make(map[string][]StreamRef), wake: make(chan struct{}, 1), giftView: make(chan struct{}, 1)}
	s.version.Store(opts.AccountVersion())
	return s, nil
}

// CurrentMembership reports whether the cached Library belongs to this sign-in.
func (s *Service) CurrentMembership() bool { return s.version.Load() == s.opts.AccountVersion() }

func (s *Service) Current(ctx context.Context) (Snapshot, error) {
	version := s.opts.AccountVersion()
	if s.version.Load() != version {
		return Snapshot{Cards: []yoto.LibraryCard{}}, nil
	}
	select {
	case s.giftView <- struct{}{}:
		defer func() { <-s.giftView }()
	case <-ctx.Done():
		return Snapshot{}, ctx.Err()
	}
	snapshot, err := s.loadEmbargoSnapshot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	if s.opts.AccountVersion() != version {
		return Snapshot{}, ErrAccountChanged
	}
	return s.quarantineView(snapshot), nil
}

// Sync preserves the prior snapshot on upstream/validation failure. Repository
// commit boundaries follow the selected layout; a cross-owner write failure may
// need a retry. The request owns its work and cancellation, without detached work.
func (s *Service) Sync(ctx context.Context) (Snapshot, error) {
	return s.syncLibrary(ctx, nil)
}

// SyncPublished is available only to the publisher. A confirmed new card
// invalidates even a recent snapshot. Normal manual requests stay throttled.
func (s *Service) SyncPublished(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.syncLibrary(ctx, ids)
	return err
}

func (s *Service) syncLibrary(ctx context.Context, ids []string) (Snapshot, error) {
	select {
	case s.operation <- struct{}{}:
	default:
		return Snapshot{}, ErrBusy
	}
	defer func() { <-s.operation }()
	now := s.opts.Now()
	if len(ids) == 0 && !s.lastAttempt.IsZero() && now.Sub(s.lastAttempt) < time.Minute {
		return Snapshot{}, ErrCooldown
	}
	if len(ids) == 0 {
		s.lastAttempt = now
	}
	version := s.opts.AccountVersion()
	cards, err := s.opts.Fetch(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	if version != s.opts.AccountVersion() {
		return Snapshot{}, ErrAccountChanged
	}
	snapshot := Snapshot{Cards: cards, SyncedAt: s.opts.Now().UnixMilli()}
	s.clearDetails() // Invalidate queued selections before membership can change.
	if err := s.opts.Repository.SaveLibrary(ctx, snapshot); err != nil {
		return Snapshot{}, err
	}
	if version != s.opts.AccountVersion() {
		return Snapshot{}, ErrAccountChanged
	}
	s.version.Store(version)
	if s.opts.AfterSync != nil {
		s.opts.AfterSync()
	}
	s.clearDetails()
	s.Wake()
	if s.opts.Quarantine != nil && s.opts.Ready != nil {
		s.applyGiftPlays(ctx, giftObservationWindow)
	}
	if !containsPublished(cards, ids) {
		return Snapshot{}, errors.New("library: card not listed yet")
	}
	return s.Current(ctx)
}

// Check provider membership before the normal gift filter hides held cards.
func containsPublished(cards []yoto.LibraryCard, ids []string) bool {
	for _, id := range ids {
		if !slices.ContainsFunc(cards, func(c yoto.LibraryCard) bool { return c.ID == id }) {
			return false
		}
	}
	return true
}
