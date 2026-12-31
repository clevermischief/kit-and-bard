package relationships

import (
	"sort"
	"strconv"
	"strings"
)

func EffectiveSeries(r Record) (string, *int64) {
	switch r.Setting.Mode {
	case "none":
		return "", nil
	case "local":
		return strings.TrimSpace(r.Setting.Title), r.Setting.Position
	}
	position, err := strconv.ParseInt(strings.TrimSpace(r.ProviderPosition), 10, 64)
	if err != nil || position < 1 || position > 10000 {
		return r.ProviderSeries, nil
	}
	return r.ProviderSeries, &position
}

func Project(records []Record, id string, revision int64) (RelationshipView, error) {
	current, found := find(records, id)
	if !found {
		return RelationshipView{}, ErrMissing
	}
	title, position := EffectiveSeries(current)
	v := RelationshipView{CardID: id, Revision: revision, Setting: current.Setting, SeriesTitle: title, Position: position,
		Versions: []RelatedCard{}, Suggestions: []RelatedCard{}, Series: []RelatedCard{}, Previous: []RelatedCard{}, Next: []RelatedCard{}}
	for _, r := range records {
		series, order := EffectiveSeries(r)
		card := r.Card
		card.Position = order
		if title != "" && Key(series) == Key(title) {
			v.Series = append(v.Series, card)
		}
		if r.Card.ID == id {
			continue
		}
		if current.WorkKey != "" && current.WorkKey == r.WorkKey {
			v.Versions = append(v.Versions, card)
		} else if suggested(current, r) {
			v.Suggestions = append(v.Suggestions, card)
		}
	}
	sortCards(v.Versions)
	sortCards(v.Suggestions)
	sortCards(v.Series)
	v.Previous, v.Next = neighbours(v.Series, position)
	if len(v.Suggestions) > 20 {
		v.Suggestions = v.Suggestions[:20]
	}
	return v, nil
}

func find(records []Record, id string) (Record, bool) {
	for _, r := range records {
		if r.Card.ID == id {
			return r, true
		}
	}
	return Record{}, false
}

func suggested(a, b Record) bool {
	if a.SourceID == b.Card.ID || b.SourceID == a.Card.ID || a.SourceID != "" && a.SourceID == b.SourceID {
		return true
	}
	return Key(a.Card.Title) == Key(b.Card.Title) && Key(a.Author) != "" && Key(a.Author) == Key(b.Author)
}

func sortCards(cards []RelatedCard) {
	sort.Slice(cards, func(i, j int) bool {
		a, b := cards[i], cards[j]
		if a.Position == nil || b.Position == nil {
			if (a.Position == nil) != (b.Position == nil) {
				return b.Position == nil
			}
		} else if *a.Position != *b.Position {
			return *a.Position < *b.Position
		}
		if Key(a.Title) != Key(b.Title) {
			return Key(a.Title) < Key(b.Title)
		}
		return a.ID < b.ID
	})
}

// Neighbours are the nearest known positions in this library, never a guessed
// catalog sequence. Multiple editions at a position remain explicit choices.
func neighbours(cards []RelatedCard, position *int64) ([]RelatedCard, []RelatedCard) {
	previous, next := []RelatedCard{}, []RelatedCard{}
	if position == nil {
		return previous, next
	}
	low, high := neighbourPositions(cards, *position)
	for _, c := range cards {
		if c.Position == nil {
			continue
		}
		if low != 0 && *c.Position == low {
			previous = append(previous, c)
		}
		if high != 0 && *c.Position == high {
			next = append(next, c)
		}
	}
	return previous, next
}

func neighbourPositions(cards []RelatedCard, position int64) (int64, int64) {
	var low, high int64
	for _, c := range cards {
		if c.Position == nil {
			continue
		}
		n := *c.Position
		if n < position && n > low {
			low = n
		}
		if n > position && (high == 0 || n < high) {
			high = n
		}
	}
	return low, high
}
