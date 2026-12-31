package history

import (
	"context"
	"time"
)

// A child who chose themselves on a jukebox before playing a card is saved as who listened to
// the entries that play starts, as if a parent had tapped their name in Who listened.
// It only fills an entry nobody has answered: a parent's answer is never replaced, and the
// parent can still change it. A household record, never read for anything pooled.

// claimKeep is how long a play's child is remembered for the entries it starts: well past
// one card, as a long story keeps its play's ID.
const claimKeep = 12 * time.Hour

// maxClaims bounds the remembered plays.
const maxClaims = 512

type heardClaim struct {
	listener int64
	sentAt   int64
}

// HeardClaim is one entry and the child a jukebox chose for the play that started it.
type HeardClaim struct {
	EntryID  string
	Listener int64
}

// heardClaimWriter saves claims only where an entry has no answer yet, and only for a
// listener profile that still exists.
type heardClaimWriter interface {
	ClaimHeard(ctx context.Context, claims []HeardClaim, now time.Time) error
}

// rememberClaim keeps a jukebox play's child. Called with s.mu held.
func (s *Service) rememberClaim(id string, listener, sentAt int64) {
	if listener <= 0 {
		return
	}
	cutoff := s.now().Add(-claimKeep).UnixMilli()
	for key, claim := range s.claims {
		if claim.sentAt < cutoff {
			delete(s.claims, key)
		}
	}
	if len(s.claims) < maxClaims {
		s.claims[id] = heardClaim{listener: listener, sentAt: sentAt}
	}
}

// claimsFor names the child for each entry started by a remembered jukebox play.
func (s *Service) claimsFor(entries []Entry) []HeardClaim {
	s.mu.Lock()
	defer s.mu.Unlock()
	var claims []HeardClaim
	for _, entry := range entries {
		if claim, ok := s.claims[entry.PlaySendID]; ok && entry.PlaySendID != "" {
			claims = append(claims, HeardClaim{EntryID: entry.ID, Listener: claim.listener})
		}
	}
	return claims
}

// saveClaims runs after the entries are saved, so each claimed entry exists.
func (s *Service) saveClaims(ctx context.Context, entries []Entry, now time.Time) error {
	writer, ok := s.repository.(heardClaimWriter)
	if !ok {
		return nil
	}
	claims := s.claimsFor(entries)
	if len(claims) == 0 {
		return nil
	}
	return writer.ClaimHeard(ctx, claims, now)
}
