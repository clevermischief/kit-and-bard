package library

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/reqid"
	"kitandbard/internal/yoto"
)

type GiftMembership struct {
	ReportedAddedAt *int64 // Provider membership date for gift review and recent additions.
	RevealAt        int64
	FirstSeen       int64
	Held            bool
	Addition        bool
}

type GiftRef struct {
	ID        string `json:"id"`
	FirstSeen int64  `json:"first_seen"`
}

type QuarantinedCard struct {
	Gift       GiftRef `json:"gift"`
	Date       *int64  `json:"added_at"`
	RevealAt   int64   `json:"reveal_at"`
	RevealDate string  `json:"reveal_date,omitempty"`
}

type LibraryAddition struct {
	At        int64 `json:"at"`
	Count     int   `json:"count"`
	Estimated bool  `json:"first_seen"`
}

type QuarantineStore interface {
	SetQuarantine(context.Context, bool) error
	ReleaseGifts(context.Context, []GiftRef) error
	HoldGifts(context.Context, []GiftRef, int64) error
	ReleasePlayedGifts(context.Context, map[string]int64) (bool, error)
}

func (s *Service) quarantineView(snapshot Snapshot) Snapshot {
	if s.opts.Quarantine == nil {
		return snapshot
	}
	cards := make([]yoto.LibraryCard, 0, len(snapshot.Cards))
	snapshot.Held = []QuarantinedCard{}
	hidden := make(map[string]bool)
	for _, card := range snapshot.Cards {
		gift := snapshot.Gifts[card.ID]
		if gift.Held {
			snapshot.Held = append(snapshot.Held, QuarantinedCard{Gift: GiftRef{card.ID, gift.FirstSeen}, Date: gift.ReportedAddedAt, RevealAt: gift.RevealAt})
			if snapshot.QuarantineEnabled {
				hidden[card.ID] = true
				continue
			}
		}
		cards = append(cards, card)
	}
	visibleRefs := make([]GiftRef, 0, len(cards))
	for _, ref := range snapshot.Memberships {
		if !hidden[ref.ID] {
			visibleRefs = append(visibleRefs, ref)
		}
	}
	snapshot.Memberships = visibleRefs
	snapshot.Additions = recentAdditions(snapshot.Cards, snapshot.Gifts)
	snapshot.Cards = cards
	s.hidden.Store(&hidden)
	return snapshot
}

func recentAdditions(cards []yoto.LibraryCard, gifts map[string]GiftMembership) []LibraryAddition {
	counts := map[LibraryAddition]int{}
	for _, card := range cards {
		gift := gifts[card.ID]
		if !gift.Addition {
			continue
		}
		item := LibraryAddition{At: gift.FirstSeen, Estimated: true}
		if gift.ReportedAddedAt != nil {
			item = LibraryAddition{At: *gift.ReportedAddedAt}
		}
		counts[item]++
	}
	result := make([]LibraryAddition, 0, len(counts))
	for item, count := range counts {
		item.Count = count
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.At == b.At {
			return !a.Estimated && b.Estimated
		}
		return a.At > b.At
	})
	return result[:min(20, len(result))]
}

// GiftHidden is the cached presentation check for the player publisher.
func (s *Service) GiftHidden(id string) bool {
	hidden := s.hidden.Load()
	return hidden != nil && (*hidden)[id]
}

func (s *Service) SetQuarantine(ctx context.Context, enabled bool) error {
	if s.opts.Quarantine == nil {
		return errors.New("quarantine unavailable")
	}
	s.clearDetails()
	defer s.clearDetails()
	if s.version.Load() != s.opts.AccountVersion() {
		return ErrAccountChanged
	}
	if err := s.opts.Quarantine.SetQuarantine(ctx, enabled); err != nil {
		return err
	}
	s.Wake()
	return nil
}

func (s *Service) ReleaseGifts(ctx context.Context, gifts []GiftRef) error {
	if s.opts.Quarantine == nil {
		return errors.New("quarantine unavailable")
	}
	if s.version.Load() != s.opts.AccountVersion() {
		return ErrAccountChanged
	}
	if err := s.opts.Quarantine.ReleaseGifts(ctx, gifts); err != nil {
		return err
	}
	s.Wake()
	return nil
}

func (s *Service) HoldGifts(ctx context.Context, gifts []GiftRef) error {
	if s.opts.Quarantine == nil {
		return errors.New("quarantine unavailable")
	}
	if s.version.Load() != s.opts.AccountVersion() {
		return ErrAccountChanged
	}
	s.clearDetails()
	if err := s.opts.Quarantine.HoldGifts(ctx, gifts, s.opts.Now().UnixMilli()); err != nil {
		return err
	}
	_, err := s.Current(ctx)
	return err
}

func (s *Service) GiftTitle(ctx context.Context, gift GiftRef) (string, error) {
	version := s.opts.AccountVersion()
	snapshot, err := s.opts.Repository.LoadLibrary(ctx)
	if err != nil {
		return "", err
	}
	if version != s.version.Load() || version != s.opts.AccountVersion() {
		return "", ErrAccountChanged
	}
	member := snapshot.Gifts[gift.ID]
	if member.Held && member.FirstSeen == gift.FirstSeen {
		for _, card := range snapshot.Cards {
			if card.ID == gift.ID {
				return card.Title, nil
			}
		}
	}
	return "", ErrCardMissing
}

// HeldCards returns the cards the embargo is hiding, with their titles and covers. It
// exists for the card scanner: a parent holding a card up to the camera has
// seen it already, and the scanner cannot recognise a cover it was never given. Every
// other view keeps to the masked list.
func (s *Service) HeldCards(ctx context.Context) ([]yoto.LibraryCard, error) {
	version := s.opts.AccountVersion()
	snapshot, err := s.opts.Repository.LoadLibrary(ctx)
	if err != nil {
		return nil, err
	}
	if version != s.version.Load() || version != s.opts.AccountVersion() {
		return nil, ErrAccountChanged
	}
	held := []yoto.LibraryCard{}
	if !snapshot.QuarantineEnabled {
		return held, nil
	}
	for _, card := range snapshot.Cards {
		if snapshot.Gifts[card.ID].Held {
			held = append(held, card)
		}
	}
	return s.PresentCards(held), nil
}

// Keep observations until the hourly membership sync can discover cards
// played before their library entry arrived. Retain only the latest time per ID.
const giftObservationWindow = 2 * time.Hour

type giftObservations struct {
	mu      sync.Mutex
	account uint64
	plays   map[string]int64
}

// ObserveGiftPlays never waits for storage on the player publication path.
func (s *Service) ObserveGiftPlays(snapshots []actor.Snapshot) {
	if s.opts.Quarantine == nil {
		return
	}
	p := &s.giftPlays
	p.mu.Lock()
	defer p.mu.Unlock()
	version := s.opts.AccountVersion()
	if p.plays == nil || p.account != version {
		p.account, p.plays = version, make(map[string]int64)
	}
	minimum := s.opts.Now().Add(-actor.FreshFor).UnixMilli()
	for _, v := range snapshots {
		if v.Connection == "online" && v.Playback == "playing" &&
			v.PlaybackObservedAt > max(0, minimum) && v.PlaybackObservedAt >= v.CardObservedAt && yoto.ValidCardID(v.CardID) {
			p.plays[v.CardID] = max(p.plays[v.CardID], v.PlaybackObservedAt)
		}
	}
}

func (s *Service) RunQuarantine(ctx context.Context) {
	if s.opts.Quarantine == nil || s.opts.Ready == nil {
		return
	}
	timer := time.NewTicker(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			ctx := reqid.Job(ctx, "quarantine")
			s.applyGiftPlays(ctx, actor.FreshFor)
			if due := s.nextExpiry.Load(); due > 0 && due <= s.opts.Now().UnixMilli() && s.opts.Ready(ctx) {
				if _, err := s.Current(ctx); err == nil {
					s.Wake()
				}
			}
		}
	}
}

func (s *Service) applyGiftPlays(ctx context.Context, window time.Duration) {
	plays, version := s.recentGiftPlays(window)
	if len(plays) == 0 || s.version.Load() != version || !s.opts.Ready(ctx) || s.opts.AccountVersion() != version {
		return
	}
	work, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// A failed write can be retried while the evidence remains eligible.
	if changed, err := s.opts.Quarantine.ReleasePlayedGifts(work, plays); err == nil && changed {
		s.Wake()
		_, _ = s.Current(work)
	}
}

func (s *Service) recentGiftPlays(window time.Duration) (map[string]int64, uint64) {
	p := &s.giftPlays
	p.mu.Lock()
	defer p.mu.Unlock()
	now := s.opts.Now()
	expired := now.Add(-giftObservationWindow).UnixMilli()
	minimum := now.Add(-window).UnixMilli()
	plays := make(map[string]int64)
	for id, at := range p.plays {
		if at <= expired {
			delete(p.plays, id)
		} else if at > minimum {
			plays[id] = at
		}
	}
	return plays, p.account
}
