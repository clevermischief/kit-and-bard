package streams

import (
	"context"
	"errors"
	"net/url"
	"sync"

	"kitandbard/internal/yoto"
)

var (
	ErrNoIcon   = errors.New("no web icon for this item")
	ErrNoStream = errors.New("no stream for this track")
)

// Cards resolves card/chapter/track keys to the addresses in a saved card
// body. A request never supplies an address, so this cannot become an open
// fetcher.
type Cards struct {
	Service *Service
	Sources func(context.Context, string) (yoto.CardSources, error)
}

// Status is a check as the browser sees it: no address.
type Status struct {
	Checked
	HomeNetwork bool
}

// Listen is what the parent's device needs to play a stream itself.
type Listen struct {
	URL         string
	Inline      bool // https: playable inside the page; http opens in a new tab
	HomeNetwork bool
}

func validKey(key string) bool { return len(key) <= 128 }

func (c Cards) Icon(ctx context.Context, card, chapter, track string) ([]byte, string, error) {
	if chapter == "" || !validKey(chapter) || !validKey(track) {
		return nil, "", ErrNoIcon
	}
	sources, err := c.Sources(ctx, card)
	if err != nil {
		return nil, "", err
	}
	raw := sources.IconURL(chapter, track)
	if raw == "" {
		return nil, "", ErrNoIcon
	}
	return c.Service.Icon(ctx, card+"\x00"+chapter+"\x00"+track, raw)
}

func (c Cards) stream(ctx context.Context, card, chapter, track string) (string, error) {
	if chapter == "" || track == "" || !validKey(chapter) || !validKey(track) {
		return "", ErrNoStream
	}
	sources, err := c.Sources(ctx, card)
	if err != nil {
		return "", err
	}
	source := sources[[2]string{chapter, track}]
	if !source.Stream || source.URL == "" {
		return "", ErrNoStream
	}
	return source.URL, nil
}

func (c Cards) Check(ctx context.Context, card, chapter, track string, fresh bool) (Status, error) {
	raw, err := c.stream(ctx, card, chapter, track)
	if err != nil {
		return Status{}, err
	}
	checked := c.Service.Check(ctx, raw, fresh)
	checked.Target = ""
	return Status{Checked: checked, HomeNetwork: homeAddress(raw)}, nil
}

// Listen hands the parent's device the address, resolving a playlist to its
// stream with a recent check, because browsers cannot play .m3u or .pls.
func (c Cards) Listen(ctx context.Context, card, chapter, track string) (Listen, error) {
	raw, err := c.stream(ctx, card, chapter, track)
	if err != nil {
		return Listen{}, err
	}
	address := raw
	if checked := c.Service.Check(ctx, raw, false); checked.Playlist && checked.Target != "" {
		address = checked.Target
	}
	u, _ := url.Parse(address)
	return Listen{URL: address, Inline: u != nil && u.Scheme == "https", HomeNetwork: homeAddress(address)}, nil
}

func homeAddress(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && HomeNetwork(u.Hostname())
}

// Ref names one stream track of a household card.
type Ref struct {
	Card, Chapter, Track string
}

// TrackStatus is one track's latest result; Known is false when it was never checked.
type TrackStatus struct {
	Ref
	Status
	Known bool
}

// Summary reports each track's latest result. With check, every track is checked now
// (shared and bounded by the service); otherwise nothing is fetched. A track whose card
// body cannot be read stays unknown.
func (c Cards) Summary(ctx context.Context, refs []Ref, check bool) []TrackStatus {
	results := make([]TrackStatus, len(refs))
	addresses := make([]string, len(refs))
	sources := map[string]yoto.CardSources{}
	for index, ref := range refs {
		results[index].Ref = ref
		cardSources, seen := sources[ref.Card]
		if !seen {
			cardSources, _ = c.Sources(ctx, ref.Card)
			sources[ref.Card] = cardSources
		}
		if source := cardSources[[2]string{ref.Chapter, ref.Track}]; source.Stream {
			addresses[index] = source.URL
		}
	}
	var wait sync.WaitGroup
	limit := make(chan struct{}, 8)
	for index, raw := range addresses {
		if raw == "" {
			continue
		}
		results[index].HomeNetwork = homeAddress(raw)
		if !check {
			results[index].Checked, results[index].Known = c.Service.Last(raw)
			continue
		}
		wait.Add(1)
		limit <- struct{}{}
		go func() {
			defer func() { <-limit; wait.Done() }()
			results[index].Checked, results[index].Known = c.Service.Check(ctx, raw, true), true
		}()
	}
	wait.Wait()
	for index := range results {
		results[index].Target = ""
	}
	return results
}

// Find is the household's stream tracks whose saved address is exactly raw (for a
// speaker bridge). The address is only compared with saved cards, never
// fetched, so a caller cannot make this an open fetcher.
func (c Cards) Find(ctx context.Context, refs []Ref, raw string) []Ref {
	found := []Ref{}
	sources := map[string]yoto.CardSources{}
	for _, ref := range refs {
		cardSources, seen := sources[ref.Card]
		if !seen {
			cardSources, _ = c.Sources(ctx, ref.Card)
			sources[ref.Card] = cardSources
		}
		if source := cardSources[[2]string{ref.Chapter, ref.Track}]; source.Stream && source.URL == raw {
			found = append(found, ref)
		}
	}
	return found
}

// Address is the saved address of one stream track, or ErrNoStream.
func (c Cards) Address(ctx context.Context, card, chapter, track string) (string, error) {
	return c.stream(ctx, card, chapter, track)
}
