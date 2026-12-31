package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"kitandbard/internal/yoto"
)

var ErrCardMissing = errors.New("card not in household library")
var ErrSelectionChanged = errors.New("card details changed; reopen card")

type detailEntry struct {
	raw        []byte
	revision   string
	account    uint64
	expires    time.Time
	selections map[string]map[string]bool
	seekable   map[string]map[string]int64
}

func (s *Service) clearDetails() {
	s.detailMu.Lock()
	defer s.detailMu.Unlock()
	clear(s.details)
	clear(s.streams)
	s.detailGeneration++
}

func (s *Service) Detail(ctx context.Context, id string) (yoto.CardDetail, error) {
	card, err := s.libraryMember(ctx, id)
	if err != nil {
		return yoto.CardDetail{}, err
	}
	account := s.opts.AccountVersion()
	s.detailMu.Lock()
	entry, found := s.details[id]
	generation := s.detailGeneration
	s.detailMu.Unlock()
	if found && entry.account == account && s.opts.Now().Before(entry.expires) {
		return decodeDetail(entry.raw)
	}
	detail, err := s.fetchDetail(ctx, card)
	if err != nil {
		return yoto.CardDetail{}, err
	}
	encoded, err := json.Marshal(detail)
	if err != nil || len(encoded) > 2<<20 {
		return yoto.CardDetail{}, errors.New("card details exceed limit")
	}
	hash := sha256.Sum256(encoded)
	detail.Revision = hex.EncodeToString(hash[:])
	encoded, err = json.Marshal(detail)
	if err != nil {
		return yoto.CardDetail{}, err
	}
	if _, err := s.libraryMember(ctx, id); err != nil {
		return yoto.CardDetail{}, err
	}
	s.detailMu.Lock()
	defer s.detailMu.Unlock()
	if account != s.opts.AccountVersion() || generation != s.detailGeneration {
		return yoto.CardDetail{}, ErrSelectionChanged
	}
	s.makeDetailSpace(len(encoded))
	s.details[id] = detailEntry{raw: encoded, revision: detail.Revision, account: account, expires: s.opts.Now().Add(5 * time.Minute), selections: detailSelections(detail), seekable: detailSeekable(detail)}
	return detail, nil
}

func (s *Service) fetchDetail(ctx context.Context, card yoto.LibraryCard) (yoto.CardDetail, error) {
	if s.opts.FetchDetail == nil {
		return yoto.CardDetail{}, errors.New("card inspection unavailable")
	}
	detail, err := s.loadOrFetchDetail(ctx, card)
	if errors.Is(err, yoto.ErrScopeMissing) {
		return yoto.CardDetail{Card: card, Chapters: []yoto.CardChapter{}, Metadata: []yoto.CardAttribute{}}, nil
	}
	if err != nil {
		return yoto.CardDetail{}, err
	}
	if detail.Card.ID != card.ID {
		return yoto.CardDetail{}, ErrSelectionChanged
	}
	if detail.Card.Description != "" {
		card.Description = detail.Card.Description
	}
	card.Title = detail.Card.Title
	if detail.Card.Kind != "" {
		card.Kind = detail.Card.Kind
	}
	if detail.Card.ChangedAt != nil {
		card.ChangedAt = detail.Card.ChangedAt
	}
	if detail.Card.Duration != nil {
		card.Duration = detail.Card.Duration
	}
	detail.Card = card
	return detail, nil
}

func (s *Service) libraryMember(ctx context.Context, id string) (yoto.LibraryCard, error) {
	if !yoto.ValidCardID(id) {
		return yoto.LibraryCard{}, ErrCardMissing
	}
	snapshot, err := s.Current(ctx)
	if err != nil {
		return yoto.LibraryCard{}, err
	}
	for _, card := range snapshot.Cards {
		if card.ID == id {
			return card, nil
		}
	}
	return yoto.LibraryCard{}, ErrCardMissing
}

func (s *Service) ValidateSelection(ctx context.Context, selection yoto.CardSelection) error {
	if _, err := s.libraryMember(ctx, selection.CardID); err != nil {
		return err
	}
	if !s.AllowStart(selection) {
		return ErrSelectionChanged
	}
	return nil
}

// AllowStart performs no I/O. The actor rechecks it at actual dispatch, after
// draining physical input. Sync/account changes invalidate queued selections.
func (s *Service) AllowStart(selection yoto.CardSelection) bool {
	s.detailMu.Lock()
	defer s.detailMu.Unlock()
	entry, exists := s.details[selection.CardID]
	if s.GiftHidden(selection.CardID) || !exists || entry.account != s.opts.AccountVersion() || entry.revision != selection.Revision || !s.opts.Now().Before(entry.expires) {
		return false
	}
	if selection.ChapterKey == "" {
		return selection.TrackKey == "" && selection.SecondsIn == nil
	}
	if selection.SecondsIn != nil {
		length, exists := entry.seekable[selection.ChapterKey][selection.TrackKey]
		return exists && *selection.SecondsIn >= 0 && int64(*selection.SecondsIn) < length
	}
	return selection.TrackKey != "" && entry.selections[selection.ChapterKey][selection.TrackKey]
}

func detailSeekable(detail yoto.CardDetail) map[string]map[string]int64 {
	result := make(map[string]map[string]int64)
	valid := detailSelections(detail)
	for _, chapter := range detail.Chapters {
		tracks := make(map[string]int64)
		for _, track := range chapter.Tracks {
			if valid[chapter.Key][track.Key] && track.Type != "stream" && track.Duration != nil && *track.Duration > 0 {
				tracks[track.Key] = *track.Duration
			}
		}
		result[chapter.Key] = tracks
	}
	return result
}

func detailSelections(detail yoto.CardDetail) map[string]map[string]bool {
	selections := make(map[string]map[string]bool)
	for _, chapter := range detail.Chapters {
		if chapter.Key == "" {
			continue
		}
		if _, duplicate := selections[chapter.Key]; duplicate {
			selections[chapter.Key] = nil
			continue
		}
		tracks := make(map[string]bool)
		for _, track := range chapter.Tracks {
			if track.Key != "" {
				if _, exists := tracks[track.Key]; exists {
					tracks[track.Key] = false
				} else {
					tracks[track.Key] = true
				}
			}
		}
		selections[chapter.Key] = tracks
	}
	return selections
}

func (s *Service) makeDetailSpace(size int) {
	total := size
	for _, entry := range s.details {
		total += len(entry.raw)
	}
	for key, entry := range s.details {
		if len(s.details) < 32 && total <= 8<<20 {
			break
		}
		delete(s.details, key)
		total -= len(entry.raw)
	}
}

func decodeDetail(raw []byte) (yoto.CardDetail, error) {
	var detail yoto.CardDetail
	err := json.Unmarshal(raw, &detail)
	return detail, err
}
