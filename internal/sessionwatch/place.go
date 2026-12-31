package sessionwatch

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/services"
	"kitandbard/internal/streamwatch"
)

const (
	// listFor is how long a service's list of addresses is kept before it is read again.
	listFor = 10 * time.Minute
	// relist is how soon the list may be read again for an address it does not hold: a card
	// made a moment ago plays an address the list has not seen yet.
	relist = 30 * time.Second
	// refusedFor is how long a service that refused is left alone. A parent who has just let
	// this key see sessions waits this long at most.
	refusedFor = 2 * time.Minute
	// failedFor is how long a service that did not answer is left alone.
	failedFor = 30 * time.Second
)

// index is what one connected service's addresses stand for, and when it may be asked again.
type index struct {
	byURL        map[string]services.Address
	read         time.Time
	listAfter    time.Time
	sessionAfter time.Time
}

// placed is a player on an address a connected service made.
type placed struct {
	player     streamwatch.Observation
	connection int64
	address    services.Address
}

// place finds, for each player, the connected service whose address it is playing. The
// player's own card says which address that is: nothing here comes from a request.
func (w *Watcher) place(ctx context.Context, players []streamwatch.Observation, now time.Time) map[int64][]placed {
	out := map[int64][]placed{}
	connections, err := w.opts.Services.Connections(ctx)
	if err != nil {
		return out
	}
	urls := map[string]string{}
	for _, player := range players {
		sources, err := w.opts.Library.Sources(ctx, player.CardID)
		if err != nil {
			continue
		}
		if source := sources[[2]string{player.ChapterKey, player.TrackKey}]; source.Stream && source.URL != "" {
			urls[player.PlayerID] = source.URL
		}
	}
	w.list(ctx, connections, urls, now)
	for _, player := range players {
		for _, connection := range connections {
			if address, ok := w.indexes[connection.ID].byURL[urls[player.PlayerID]]; ok && urls[player.PlayerID] != "" {
				out[connection.ID] = append(out[connection.ID], placed{player: player, connection: connection.ID, address: address})
				break
			}
		}
	}
	return out
}

// list reads each service's addresses when its list is old, or when a player is on an
// address no list holds and the list has not just been read.
func (w *Watcher) list(ctx context.Context, connections []services.Connection, urls map[string]string, now time.Time) {
	w.keep(connections)
	unknown := false
	for _, url := range urls {
		unknown = unknown || !w.holds(url)
	}
	for _, connection := range connections {
		found := w.indexes[connection.ID]
		age := now.Sub(found.read)
		stale := found.read.IsZero() || age >= listFor || (unknown && age >= relist)
		if !connection.HasKey || !stale || now.Before(found.listAfter) {
			continue
		}
		addresses, err := w.opts.Services.Addresses(ctx, connection.ID)
		if err != nil {
			found.listAfter = now.Add(pause(err))
			continue
		}
		found.byURL, found.read = make(map[string]services.Address, len(addresses)), now
		for _, address := range addresses {
			found.byURL[address.URL] = address
		}
	}
}

// keep drops the lists of services that are no longer connected and starts one for each new.
func (w *Watcher) keep(connections []services.Connection) {
	kept := map[int64]*index{}
	for _, connection := range connections {
		if found, ok := w.indexes[connection.ID]; ok {
			kept[connection.ID] = found
		} else {
			kept[connection.ID] = &index{byURL: map[string]services.Address{}}
		}
	}
	w.indexes = kept
}

// holds reports whether any service's list has this address.
func (w *Watcher) holds(url string) bool {
	for _, found := range w.indexes {
		if _, here := found.byURL[url]; here {
			return true
		}
	}
	return false
}

// sessions reads what a service is playing, unless it refused or failed a moment ago.
func (w *Watcher) sessions(ctx context.Context, connection int64, now time.Time) ([]services.Session, bool) {
	found := w.indexes[connection]
	if found == nil || now.Before(found.sessionAfter) {
		return nil, false
	}
	sessions, err := w.opts.Services.Sessions(ctx, connection)
	if err != nil {
		found.sessionAfter = now.Add(pause(err))
		return nil, false
	}
	return sessions, true
}

// pause is how long to leave a service alone after a failure: longer when it said no than
// when it did not answer.
func pause(err error) time.Duration {
	var failure services.Failure
	if errors.As(err, &failure) {
		switch failure.Code {
		case services.FailGrant, services.FailNotFound, services.FailKey, services.FailRefused:
			return refusedFor
		}
	}
	return failedFor
}
