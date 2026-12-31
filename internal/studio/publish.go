package studio

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/cardhistory"
	"kitandbard/internal/yoto"
)

// recordTimeout bounds saving a card Yoto has already made, even when the request has gone.
const recordTimeout = 5 * time.Second

// Published is the result of making a draft's cards.
type Published struct {
	LibrarySyncFailed bool
	Draft             Draft
	Cards             []PublishedCard
	Finished          bool // every card is in the account and the draft is gone
}

// PublishedCard is one card made or replaced on Yoto.
type PublishedCard struct {
	CardID  string
	Title   string
	Items   int
	Seconds float64
}

// Publish makes the draft's cards on Yoto, one per planned part. A card made from
// this draft before has its content replaced, so a retry after a failure part-way never
// makes a second copy: each card's ID is saved in the draft as soon as Yoto returns it.
// A draft with problems returns builder.Problems and touches nothing.
func (s *Service) Publish(ctx context.Context, id, revision int64) (Published, error) {
	out, err := s.publishDraft(ctx, id, revision)
	if err == nil && out.Finished && out.Draft.Body.Edit == nil && s.opts.SyncLibrary != nil {
		ids := make([]string, 0, len(out.Cards))
		for _, card := range out.Cards {
			ids = append(ids, card.CardID)
		}
		// The card is already saved. A Library read must never turn it into a failed write.
		read, cancel := context.WithTimeout(ctx, 50*time.Second)
		defer cancel()
		out.LibrarySyncFailed = s.opts.SyncLibrary(read, ids) != nil
	}
	return out, err
}

func (s *Service) publishDraft(ctx context.Context, id, revision int64) (Published, error) {
	s.publish.Lock()
	defer s.publish.Unlock()
	d, err := s.opts.Store.Draft(ctx, id)
	if err != nil {
		return Published{}, err
	}
	if d.Revision != revision {
		return Published{}, ErrConflict
	}
	if d.Body.Edit != nil {
		return s.updateCard(ctx, d)
	}
	out := Published{Draft: d}
	if p := builder.Validate(d.Body.Draft, s.limits); len(p) > 0 {
		return out, p
	}
	numerals, err := s.Numerals(ctx)
	if err != nil {
		return out, err
	}
	chosen, err := s.sentCover(ctx, d.Body.Cover)
	if err != nil {
		return out, err
	}
	// Consume permission to publish automatically before the first write.
	// If the process stops after the provider accepts a card but before its ID
	// reaches the draft, a new worker must leave reconciliation to the parent.
	if d.Body.AutoAdd {
		d.Body.AutoAdd, d.Body.AddFailed = false, AddFailedUncertain
		d, err = s.opts.Store.UpdateDraft(ctx, s.opts.Now(), d)
		if err != nil {
			return out, err
		}
	}
	return s.publishParts(ctx, d, numerals, s.newCardCover(chosen))
}

func (s *Service) publishParts(ctx context.Context, d Draft, numerals []string, cover string) (Published, error) {
	out := Published{Draft: d}
	for i, part := range builder.Plan(d.Body.Items, s.limits) {
		cardID := ""
		if i < len(d.Body.Cards) {
			cardID = d.Body.Cards[i]
		}
		card, err := builder.Card(cardID, PartTitle(d.Body.Title, part), d.Body.Description, withNumerals(part.Items, numerals), s.limits)
		if err != nil {
			return out, err
		}
		card.Metadata.Cover = &yoto.CardCover{ImageL: yoto.CoverImageURL(cover)}
		if card.CardID, err = s.savePart(ctx, card, d.Body); err != nil {
			return out, err
		}
		if d, err = s.recordCard(ctx, d, i, card); err != nil {
			return out, err
		}
		out.Draft = d
		out.Cards = append(out.Cards, PublishedCard{CardID: card.CardID, Title: card.Title, Items: len(part.Items),
			Seconds: card.Metadata.Media.Duration})
	}
	// Every part is made: the draft is done. A failure part-way keeps it, so trying again
	// replaces the cards already made instead of making copies.
	s.closeDraft(ctx, d)
	out.Finished = true
	return out, nil
}

// A retry can replace a part that was already published. Check its current owner and
// preserve the remote edition before writing, just as when editing an existing card.
func (s *Service) savePart(ctx context.Context, card yoto.Card, draft Body) (string, error) {
	if card.CardID == "" {
		return s.opts.Yoto.CreateCard(ctx, card)
	}
	fresh, err := s.ownedContent(ctx, card.CardID)
	if err != nil {
		return "", err
	}
	if err = s.observe(ctx, fresh, "sync", 0); err != nil {
		return "", err
	}
	if expected := draft.PartDigests[card.CardID]; expected != "" {
		if err = checkEditBase(fresh, &Edit{Digest: expected, CardID: card.CardID}); err != nil {
			return "", err
		}
	}
	id, err := s.opts.Yoto.CreateCard(ctx, card)
	if err != nil || id != card.CardID {
		return "", ErrSaveUncertain
	}
	return id, nil
}

// recordCard saves card n's ID in the draft and the card body in the Studio store.
func (s *Service) recordCard(ctx context.Context, d Draft, n int, card yoto.Card) (Draft, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	now := s.opts.Now()
	d.Body.Cards = slices.Clone(d.Body.Cards)
	for len(d.Body.Cards) <= n {
		d.Body.Cards = append(d.Body.Cards, "")
	}
	d.Body.Cards[n] = card.CardID
	raw, err := json.Marshal(card)
	if err != nil {
		return d, err
	}
	digest, err := cardhistory.Fingerprint(raw, card.CardID)
	if err != nil {
		return d, err
	}
	d.Body.PartDigests = maps.Clone(d.Body.PartDigests)
	if d.Body.PartDigests == nil {
		d.Body.PartDigests = map[string]string{}
	}
	d.Body.PartDigests[card.CardID] = digest
	saved, err := s.opts.Store.UpdateDraft(ctx, now, d)
	if err != nil {
		return d, err
	}
	err = s.opts.Store.SaveCard(ctx, now, card.CardID, card.Title, raw)
	if err != nil {
		s.reindexSoon()
		return saved, errors.Join(ErrSaveUncertain, err)
	}
	return saved, nil
}

// newCardCover is the cover a new card gets: the parent's own picture as it is, or the
// ready-made one chosen with any random half filled in, or one at random so no card is left
// blank. Every part of a long book gets the same one.
func (s *Service) newCardCover(chosen string) string {
	if yoto.UploadedCoverURL(chosen) != "" {
		return chosen // the parent's own picture
	}
	if chosen == "" {
		chosen = yoto.RandomCoverPart + "_" + yoto.RandomCoverPart
	}
	return yoto.ResolveCover(chosen, s.opts.Random)
}
