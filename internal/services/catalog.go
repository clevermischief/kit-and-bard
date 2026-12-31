package services

import (
	"context"
	"net/http"
	"net/url"
)

// MaxItems is how many titles are read from one service before the list is cut.
const MaxItems = 2000

const (
	maxPages   = 100
	maxCursor  = 1024
	maxStreams = 2000

	connectionFormat = "media-connection"
	catalogProfile   = "media-catalog"
)

// catalog calls the media-catalog profile, major 1. A read here changes nothing at the
// service; only streams makes an address.
type catalog struct {
	caller
}

// offer is what a connection answer says of this profile: the service's own name and the
// features of its catalog.
type offer struct {
	Name     string
	Features []string
	Grants   []string
	Reports  bool // listening-reports, major 1, is listed
}

// connection asks what the service is. It answers only for a media-connection, version 1,
// that lists media-catalog, major 1; other profiles are ignored.
func (c catalog) connection(ctx context.Context, t target) (offer, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodGet, segments: []string{"connection"}})
	if err != nil {
		return offer{}, err
	}
	var w wireConnection
	if err := decode(data, &w); err != nil {
		return offer{}, err
	}
	if w.Format != connectionFormat || w.Version != 1 {
		return offer{}, Failure{Code: FailFormat}
	}
	found, ok := offer{Name: clip(w.Name, maxName), Grants: grantList(w.Grants)}, false
	for _, profile := range w.Profiles {
		switch {
		case profile.ID == catalogProfile && profile.Major == 1 && !ok:
			found.Features, ok = featureList(profile.Features), true
		case profile.ID == reportsProfile && profile.Major == 1:
			found.Reports = true
		}
	}
	if !ok {
		return offer{}, Failure{Code: FailProfile}
	}
	return found, nil
}

func (c catalog) sources(ctx context.Context, t target) ([]Source, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodGet, segments: []string{"sources"}})
	if err != nil {
		return nil, err
	}
	var w wireSources
	if err := decode(data, &w); err != nil {
		return nil, err
	}
	out, seen := []Source{}, map[string]bool{}
	for _, source := range w.Sources {
		name := clip(source.Name, 100)
		if !validID(source.ID) || name == "" || seen[source.ID] || len(out) == maxSources {
			continue
		}
		seen[source.ID] = true
		out = append(out, Source{ID: source.ID, Name: name, Kinds: kindsFrom(source.Kinds), Icon: source.Icon, Files: source.Files})
	}
	return out, nil
}

// items reads the titles the key may see, following the service's cursor until the list
// ends, MaxItems titles are read or the service has been asked maxPages times.
func (c catalog) items(ctx context.Context, t target, filter ItemFilter) (ItemList, error) {
	query := url.Values{}
	if filter.Source != "" {
		query.Set("source", filter.Source)
	}
	if filter.Kind != "" {
		query.Set("kind", filter.Kind)
	}
	list, ids, cursors := ItemList{Items: []Item{}}, map[string]bool{}, map[string]bool{}
	for range maxPages {
		items, next, err := c.page(ctx, t, query)
		if err != nil {
			return ItemList{}, err
		}
		if list.add(items, ids); list.Truncated || next == "" {
			return list, nil
		}
		if cursors[next] {
			return ItemList{}, Failure{Code: FailAnswer} // a cursor that comes round again never ends
		}
		if len(list.Items) == MaxItems {
			break
		}
		cursors[next] = true
		query.Set("cursor", next)
	}
	list.Truncated = true
	return list, nil
}

// add appends the titles not yet in the list, and marks the list cut when one does not fit.
func (l *ItemList) add(items []Item, ids map[string]bool) {
	for _, item := range items {
		if ids[item.ID] {
			continue
		}
		if len(l.Items) == MaxItems {
			l.Truncated = true
			return
		}
		ids[item.ID] = true
		l.Items = append(l.Items, item)
	}
}

// page reads one answer of the list and the cursor of the next, "" at the end.
func (c catalog) page(ctx context.Context, t target, query url.Values) ([]Item, string, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodGet, segments: []string{"items"}, query: query})
	if err != nil {
		return nil, "", err
	}
	var w wireItems
	if err := decode(data, &w); err != nil {
		return nil, "", err
	}
	items := make([]Item, 0, len(w.Items))
	for _, raw := range w.Items {
		if item, ok := itemFrom(raw); ok {
			items = append(items, item)
		}
	}
	if w.NextCursor == nil {
		return items, "", nil
	}
	if len(*w.NextCursor) > maxCursor {
		return nil, "", Failure{Code: FailAnswer}
	}
	return items, *w.NextCursor, nil
}

// item reads one title with its description and parts.
func (c catalog) item(ctx context.Context, t target, id string) (Item, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodGet, segments: []string{"items", id}})
	if err != nil {
		return Item{}, err
	}
	var w wireItem
	if err := decode(data, &w); err != nil {
		return Item{}, err
	}
	item, ok := itemFrom(w)
	if !ok || item.ID != id {
		return Item{}, Failure{Code: FailAnswer}
	}
	return item, nil
}

// picture reads a title's cover or a source's icon.
func (c catalog) picture(ctx context.Context, t target, segments ...string) (Image, error) {
	data, media, err := c.do(ctx, t, call{method: http.MethodGet, segments: segments, image: true})
	if err != nil {
		return Image{}, err
	}
	return Image{ContentType: media, Data: data}, nil
}

// streams asks for a title's address or addresses. It is the only call that makes anything
// at the service, and asking again with the same request returns the same address. An
// answer for another title or another listener than was asked for is refused, so a parent's
// choice of who a card is for is never changed quietly.
func (c catalog) streams(ctx context.Context, t target, id string, req StreamRequest) (Streams, error) {
	data, _, err := c.do(ctx, t, call{method: http.MethodPost, segments: []string{"items", id, "streams"},
		body: wireStreamRequest(req)})
	if err != nil {
		return nil, err
	}
	var w wireStreams
	if err := decode(data, &w); err != nil {
		return nil, err
	}
	if len(w.Streams) == 0 || len(w.Streams) > maxStreams {
		return nil, Failure{Code: FailAnswer}
	}
	out := make(Streams, 0, len(w.Streams))
	for _, stream := range w.Streams {
		other := stream.Item != "" && stream.Item != id || stream.Listener != nil && stream.Listener.ID != req.Listener
		if other || !streamAddress(stream.URL) {
			return nil, Failure{Code: FailAnswer}
		}
		out = append(out, Stream{Title: streamTitle(stream), URL: stream.URL, Format: CardFormat(stream.ContentType)})
	}
	return out, nil
}
