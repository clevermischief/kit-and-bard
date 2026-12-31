package library

import (
	"context"
	"errors"
	"log/slog"
	"unicode"
	"unicode/utf8"

	"kitandbard/internal/yoto"
)

var ErrAnnotationConflict = errors.New("card annotation changed")
var ErrAnnotationInvalid = errors.New("invalid card annotation")

type Annotation struct {
	Visibility string `json:"visibility"`
	CardID     string `json:"card_id"`
	Pinned     bool   `json:"pinned"`
	Notes      string `json:"notes"`
	Revision   int64  `json:"revision"`
}

func (Annotation) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

type AnnotationSummary struct {
	Revision   int64  `json:"revision"`
	Visibility string `json:"visibility"`
	CardID     string `json:"card_id"`
	Pinned     bool   `json:"pinned"`
	HasNotes   bool   `json:"has_notes"`
}
type Annotations struct {
	Cards []AnnotationSummary `json:"cards"`
}
type AnnotationStore interface {
	LoadAnnotations(context.Context) ([]AnnotationSummary, error)
	Annotation(context.Context, string) (Annotation, error)
	SaveAnnotation(context.Context, Annotation) (Annotation, error)
	SaveVisibility(context.Context, VisibilityChange) (Annotations, error)
}

func ValidVisibility(value string) bool {
	return value == "library" || value == "archived"
}

func ValidAnnotation(a Annotation) bool {
	if !ValidVisibility(a.Visibility) {
		return false
	}
	if !yoto.ValidCardID(a.CardID) || a.Revision < 0 || a.Revision >= 9007199254740991 || len(a.Notes) > 16000 || !utf8.ValidString(a.Notes) {
		return false
	}
	units := 0
	for _, r := range a.Notes {
		units++
		if r > 0xffff {
			units++
		}
		if units > 4000 {
			return false
		}
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return false
		}
	}
	return true
}
func (s *Service) Annotations(ctx context.Context) (Annotations, error) {
	snapshot, err := s.Current(ctx)
	result := Annotations{Cards: []AnnotationSummary{}}
	if err != nil {
		return result, err
	}
	if s.opts.Annotations == nil || len(snapshot.Cards) == 0 {
		return result, nil
	}
	version := s.opts.AccountVersion()
	cards, err := s.opts.Annotations.LoadAnnotations(ctx)
	if version != s.opts.AccountVersion() || s.version.Load() != version {
		return result, ErrAccountChanged
	}
	if err != nil {
		return result, err
	}
	result.Cards = cards
	return result, nil
}
func (s *Service) SaveAnnotation(ctx context.Context, a Annotation) (Annotation, error) {
	if !ValidAnnotation(a) {
		return Annotation{}, ErrAnnotationInvalid
	}
	snapshot, err := s.Current(ctx)
	if err != nil {
		return Annotation{}, err
	}
	member := false
	for _, card := range snapshot.Cards {
		if card.ID == a.CardID {
			member = true
			break
		}
	}
	if !member {
		return Annotation{}, ErrCardMissing
	}
	if s.opts.Annotations == nil {
		return Annotation{}, errors.New("annotations unavailable")
	}
	return s.opts.Annotations.SaveAnnotation(ctx, a)
}

func (s *Service) Annotation(ctx context.Context, id string) (Annotation, error) {
	if !yoto.ValidCardID(id) {
		return Annotation{}, ErrAnnotationInvalid
	}
	snapshot, err := s.Current(ctx)
	if err != nil {
		return Annotation{}, err
	}
	member := false
	for _, card := range snapshot.Cards {
		if card.ID == id {
			member = true
			break
		}
	}
	if !member {
		return Annotation{}, ErrCardMissing
	}
	if s.opts.Annotations == nil {
		return Annotation{}, errors.New("annotations unavailable")
	}
	version := s.opts.AccountVersion()
	result, err := s.opts.Annotations.Annotation(ctx, id)
	if version != s.opts.AccountVersion() || s.version.Load() != version {
		return Annotation{}, ErrAccountChanged
	}
	return result, err
}
