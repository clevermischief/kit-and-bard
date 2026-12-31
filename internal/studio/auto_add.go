package studio

import (
	"context"
	"errors"
	"slices"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/yoto"
)

// maxAdded bounds the cards the server remembers having added by itself.
const maxAdded = 32

// Why a card could not be added by the server, in the codes the page already words for
// adding a card by hand.
const (
	AddFailedSignIn    = "studio_sign_in_required"
	AddFailedChanged   = "card_changed"        // a card made from the draft was changed elsewhere
	AddFailedUncertain = "card_save_uncertain" // Yoto may or may not have taken it
	AddFailedYoto      = "builder_unavailable"
)

// Added is a draft whose cards the server added to the account by itself.
type Added struct {
	LibrarySyncFailed bool
	Draft             int64
	Titles            []string
	At                time.Time
}

// addSoon asks Run to look for drafts that may add themselves. It never blocks: one look
// already asked for covers this one too.
func (s *Service) addSoon() {
	select {
	case s.addJobs <- struct{}{}:
	default:
	}
}

// Added lists the cards the server added by itself in the last day, newest first. They are
// kept in memory, so a restart forgets them; the cards are in the account all the same.
func (s *Service) Added() []Added {
	now := s.opts.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.added = slices.DeleteFunc(s.added, func(a Added) bool { return now.Sub(a.At) > keepFor })
	out := slices.Clone(s.added)
	slices.Reverse(out)
	return out
}

// addReady adds every draft that asked for it and has nothing left to wait for. Looks run
// one after another: a second look that read a draft while Yoto was refusing it would ask
// again, and a card Yoto may have taken could be made twice.
func (s *Service) addReady(ctx context.Context) {
	s.addRun.Lock()
	defer s.addRun.Unlock()
	drafts, err := s.opts.Store.Drafts(ctx, 200)
	if err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: list drafts to add", "err", err)
		return
	}
	for _, d := range drafts {
		if ctx.Err() != nil {
			return
		}
		if d.Body.AutoAdd && d.Body.Edit == nil {
			s.addByItself(ctx, d)
		}
	}
}

// addByItself adds one draft's cards if every file is ready and nothing is left to fix.
// The draft is written only then, so an open page keeps saving it until that
// moment; a save that got in first wins, and asks again. When Yoto refuses, the draft
// stays, loses the tick and says why, so nothing is tried twice without the parent.
func (s *Service) addByItself(ctx context.Context, d Draft) {
	for _, job := range s.forgotten(d.Body.Draft) {
		if err := s.follow(job); err != nil {
			return
		}
	}
	settled, changed, p := s.settle(d.Body.Draft)
	if p.Waiting > 0 || p.Failed > 0 || len(builder.Validate(settled, s.limits)) > 0 {
		return
	}
	if changed {
		d.Body.Draft = settled
		saved, err := s.opts.Store.UpdateDraft(ctx, s.opts.Now(), d)
		if err != nil {
			return
		}
		d = saved
	}
	out, err := s.Publish(ctx, d.ID, d.Revision)
	switch {
	case err == nil && out.Finished:
		s.rememberAdded(d.ID, out.Cards, out.LibrarySyncFailed)
	case err == nil, errors.Is(err, ErrConflict), errors.Is(err, ErrNotFound), ctx.Err() != nil:
		// The page got there first, or the server is stopping: the next look decides.
	default:
		s.addFailed(ctx, out.Draft, addFailure(err))
	}
}

func (s *Service) rememberAdded(draft int64, cards []PublishedCard, failed bool) {
	added := Added{LibrarySyncFailed: failed, Draft: draft, At: s.opts.Now()}
	for _, card := range cards {
		added.Titles = append(added.Titles, card.Title)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.added = append(s.added, added)
	if len(s.added) > maxAdded {
		s.added = slices.Delete(s.added, 0, len(s.added)-maxAdded)
	}
}

// addFailed takes the tick off the draft and keeps the reason with it. The cards already
// made stay recorded, so adding it again replaces them.
func (s *Service) addFailed(ctx context.Context, attempted Draft, reason string) {
	id := attempted.ID
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	s.opts.Logger.WarnContext(ctx, "studio: a card could not be added by itself", "draft", id, "reason", reason)
	current, err := s.opts.Store.Draft(ctx, id)
	if err != nil || current.Revision != attempted.Revision {
		return
	}
	current.Body.AutoAdd, current.Body.AddFailed = false, reason
	if _, err := s.opts.Store.UpdateDraft(ctx, s.opts.Now(), current); err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: keep why a card was not added", "draft", id, "err", err)
	}
}

func addFailure(err error) string {
	switch {
	case errors.Is(err, yoto.ErrSignInRequired), errors.Is(err, yoto.ErrScopeMissing):
		return AddFailedSignIn
	case errors.Is(err, ErrCardChanged):
		return AddFailedChanged
	case errors.Is(err, ErrSaveUncertain):
		return AddFailedUncertain
	}
	return AddFailedYoto
}
