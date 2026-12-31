package studio

import (
	"context"
	"errors"

	"kitandbard/internal/builder"
	"kitandbard/internal/cardhistory"
	"kitandbard/internal/yoto"
)

// updateCard saves a draft that edits a published card. Yoto's card is read fresh: if
// it changed since the draft was opened, nothing is saved. Otherwise the card is rebuilt
// from that body, its previous body is kept for undo, and the draft is done.
func (s *Service) updateCard(ctx context.Context, d Draft) (Published, error) {
	out, edit := Published{Draft: d}, d.Body.Edit
	if p := builder.Validate(d.Body.Draft, s.limits); len(p) > 0 {
		return out, p
	}
	if s.opts.Writer == nil {
		return out, ErrNotEditable
	}
	fresh, err := s.editableNow(ctx, edit.CardID)
	if err != nil {
		return out, err
	}
	if err = s.observe(ctx, fresh, "sync", 0); err != nil {
		return out, err
	}
	if err = checkEditBase(fresh, edit); err != nil {
		return out, err
	}
	draft, err := s.savedDraft(ctx, d.Body.Draft)
	if err != nil {
		return out, err
	}
	body, totals, err := editedCard(fresh.Source, edit.CardID, draft)
	if err != nil {
		return out, err
	}
	if totals.over(s.limits) {
		return out, builder.Problems{{Code: builder.CodeCardFull}}
	}
	if err = s.writeEdition(ctx, fresh, body, "studio", 0); err != nil {
		return out, err
	}
	id := edit.CardID
	out.Cards = []PublishedCard{{CardID: id, Title: d.Body.Title, Items: len(d.Body.Items), Seconds: totals.seconds}}
	s.closeDraft(ctx, d)
	out.Finished = true
	return out, nil
}

func checkEditBase(fresh yoto.OwnCardBody, edit *Edit) error {
	if edit.Digest == "" {
		if max(fresh.UpdatedAt.UnixMilli(), 0) != edit.UpdatedAt {
			return ErrCardChanged
		}
		return nil
	}
	digest, err := cardhistory.Fingerprint(fresh.Source, edit.CardID)
	if err != nil {
		return err
	}
	if digest != edit.Digest {
		return ErrCardChanged
	}
	return nil
}

// savedDraft is the draft as an update writes it: a cover kept here sent to Yoto, a random half of the cover drawn once,
// here, and Yoto's numerals on chapters left without an icon.
func (s *Service) savedDraft(ctx context.Context, draft builder.Draft) (builder.Draft, error) {
	var err error
	if draft.Cover, err = s.sentCover(ctx, draft.Cover); err != nil {
		return draft, err
	}
	if draft.Cover != "" && yoto.UploadedCoverURL(draft.Cover) == "" {
		draft.Cover = yoto.ResolveCover(draft.Cover, s.opts.Random)
	}
	draft.Items, err = s.numbered(ctx, draft.Items)
	return draft, err
}

// closeDraft removes a draft whose cards are all in the account, and reads the cards again so
// the library shows the change. Later changes go through editing the card.
func (s *Service) closeDraft(ctx context.Context, d Draft) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if current, err := s.opts.Store.Draft(ctx, d.ID); err == nil {
		if err := s.opts.Store.DeleteDraft(ctx, current.ID, current.Revision); err != nil && !errors.Is(err, ErrNotFound) {
			s.opts.Logger.WarnContext(ctx, "studio: remove finished draft", "err", err)
		}
	}
	s.reindexSoon()
}

// UndoUpdate puts back the body a card had before its last update made here.
func (s *Service) UndoUpdate(ctx context.Context, cardID string) error {
	rows, err := s.opts.Store.Editions(ctx, cardID)
	if err != nil {
		return err
	}
	if len(rows) < 2 {
		return ErrNotFound
	}
	pick := cardhistory.Selection{From: rows[1].Number, Against: rows[0].Number, Whole: true, Expected: rows[0].Digest}
	_, err = s.RestoreEdition(ctx, cardID, pick, true)
	return err
}
