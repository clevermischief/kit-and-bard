// Package cards resolves bounded, household-private card titles for player views.
package cards

import (
	"sort"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

const (
	CacheLimit = 512
	RetryAfter = 5 * time.Minute
)

type Title struct {
	ID, Name, Version string
	FetchedAt         int64
	Presentation      *yoto.CardPresentation
}

// Fleet contains only the latest visible projections, never a library listing.
type Fleet struct {
	Status       string
	Players      []actor.Snapshot
	Titles       map[string]string
	Presentation map[string]*yoto.CardPresentation
	Replace      bool
}

func validTitle(title Title) bool {
	return yoto.ValidCardID(title.ID) && yoto.ValidCardTitle(title.Name) && yoto.ValidCardVersion(title.Version) && title.FetchedAt >= 0
}

// references prefers active card hints over historical ones. Opaque versions
// are compared for equality only; they do not establish receipt freshness.
func references(snapshots []actor.Snapshot) map[string]string {
	result := make(map[string]string)
	for _, snapshot := range snapshots {
		if yoto.ValidCardID(snapshot.SlotCardID) {
			mergeReference(result, snapshot.SlotCardID, "")
		}
		if yoto.ValidCardID(snapshot.LastCardID) {
			mergeReference(result, snapshot.LastCardID, snapshot.LastCardVersion)
		}
	}
	for _, snapshot := range snapshots {
		if snapshot.CardPresence == "physical" || snapshot.CardPresence == "remote" {
			if yoto.ValidCardID(snapshot.CardID) {
				mergeReference(result, snapshot.CardID, snapshot.CardVersion)
			}
		}
	}
	return result
}

func mergeReference(refs map[string]string, id, version string) {
	if !yoto.ValidCardVersion(version) {
		return
	}
	if _, exists := refs[id]; !exists || version != "" {
		refs[id] = version
	}
}

func sortedIDs(refs map[string]string) []string {
	ids := make([]string, 0, len(refs))
	for id := range refs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
