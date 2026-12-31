// Package icons merges the static 16×16 icons a chapter can show, from every source behind
// one interface: the household's own cards, Yoto's named icons and the icons
// the account uploaded. It folds identical pictures together and groups near-identical
// ones. It does no I/O; callers hand it what they hold.
package icons

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"kitandbard/internal/builder"
)

// Source is where an icon was found. One icon may come from several.
type Source uint8

const (
	FromCards   Source = 1 << iota // used on the household's own MYO cards
	FromYoto                       // one of Yoto's named public icons
	FromUploads                    // uploaded by this account
	FromLibrary                    // on a card in the household's library, official ones too
)

// Use is one chapter of the household's own cards that shows an icon.
type Use struct {
	CardID    string
	CardTitle string
	Title     string // the chapter's title, as the card library shows it
}

// Icon is one static icon reference with what is known about it.
type Icon struct {
	Ref     string // "yoto:#<mediaId>"
	Title   string // Yoto's name, else the title most chapters using it share, else ""
	Sources Source
	Uses    []Use // at most MaxUses, in the order found
	Count   int   // every chapter that uses it, even past MaxUses
	// AddedAt is when the account uploaded it, or when the first card showing it joined the
	// library; zero when unknown.
	AddedAt time.Time

	// Set by Arrange once the icon's image has been read.
	SameAs []string // other references with exactly these pixels, folded into this entry
	Group  int      // variant group, numbered from 1; 0 is none
	Width  int      // 0 until read
	Height int
	Frames int // more than 1 is animated
}

const (
	MaxUses  = 20    // uses kept per icon; Count still counts the rest
	MaxIcons = 10000 // icons in one merged list
)

// Merge joins icon lists from several sources into one entry per reference, dropping
// anything that is not a valid static reference. A Yoto name, or the local name of an
// upload, wins over a title taken from the chapters that use the icon. The most used come first (by card references, never plays), then named icons by name, then the rest by reference.
func Merge(lists ...[]Icon) []Icon {
	m := merger{byRef: map[string]*Icon{}}
	for _, list := range lists {
		for _, in := range list {
			m.add(in)
		}
	}
	merged := make([]Icon, 0, len(m.order))
	for _, ref := range m.order {
		icon := *m.byRef[ref]
		if icon.Title == "" {
			icon.Title = commonTitle(icon.Uses)
		}
		merged = append(merged, icon)
	}
	slices.SortStableFunc(merged, compare)
	return merged
}

type merger struct {
	byRef map[string]*Icon
	order []string
}

func (m *merger) add(in Icon) {
	if !builder.ValidIconRef(in.Ref) {
		return
	}
	out := m.byRef[in.Ref]
	if out == nil {
		if len(m.order) >= MaxIcons {
			return
		}
		out = &Icon{Ref: in.Ref}
		m.byRef[in.Ref] = out
		m.order = append(m.order, in.Ref)
	}
	if in.Sources&(FromYoto|FromUploads) != 0 && in.Title != "" { // an upload's title is its local name
		out.Title = in.Title
	}
	out.Sources |= in.Sources
	if !in.AddedAt.IsZero() && (out.AddedAt.IsZero() || in.AddedAt.Before(out.AddedAt)) {
		out.AddedAt = in.AddedAt
	}
	out.Count += max(in.Count, len(in.Uses))
	out.Uses = append(out.Uses, in.Uses[:min(len(in.Uses), MaxUses-len(out.Uses))]...)
}

func compare(a, b Icon) int {
	if c := cmp.Compare(b.Count, a.Count); c != 0 {
		return c
	}
	if (a.Title == "") != (b.Title == "") {
		if a.Title == "" {
			return 1
		}
		return -1
	}
	if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
		return c
	}
	return strings.Compare(a.Ref, b.Ref)
}

// commonTitle is the chapter title most uses share; ties go to the first found.
func commonTitle(uses []Use) string {
	counts := map[string]int{}
	best := ""
	for _, u := range uses {
		title := strings.TrimSpace(u.Title)
		if title == "" {
			continue
		}
		counts[title]++
		if counts[title] > counts[best] {
			best = title
		}
	}
	return best
}
