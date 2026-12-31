package main

import (
	"context"
	"slices"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/listening"
	"kitandbard/internal/server"
)

// newListening builds the daily totals, finished cards and reports of Stats and In review.
func newListening(ctx context.Context, opts runtimeOptions, collector *history.Service) (*listening.Service, error) {
	options := listening.Options{Store: opts.players.totals, Chapters: opts.players.chapters, Titles: opts.players.totalTitles,
		Zone: func() *time.Location {
			if located, ok := opts.accounts.Zone.(interface{ Location() *time.Location }); ok {
				return located.Location()
			}
			return time.UTC
		},
		HistoryDays: func() int { return collector.Retention().Days }, Now: time.Now, Logger: opts.logger}
	if opts.collection != nil {
		options.Hidden = opts.collection.GiftHidden
	}
	if opts.notifications != nil {
		options.Ready = opts.notifications.ReviewReady
	}
	if opts.accounts.Heard != nil && opts.accounts.Listeners != nil {
		options.Listeners = whoListened{heard: opts.accounts.Heard, profiles: opts.accounts.Listeners}
	}
	service, err := listening.New(ctx, options)
	if err != nil {
		return nil, err
	}
	opts.accounts.Listening = service
	return service, nil
}

// whoListened is who listened as the report of one child reads it.
type whoListened struct {
	heard    server.HeardSource
	profiles server.ListenerSource
}

func (w whoListened) HeardBetween(ctx context.Context, from, to time.Time) ([]listeners.Heard, error) {
	return w.heard.HeardBetween(ctx, from, to)
}

func (w whoListened) LinkedPlayers(ctx context.Context, listener int64) ([]string, error) {
	overview, err := w.profiles.Overview(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(overview.Listeners, func(p listeners.Listener) bool { return p.ID == listener })
	if i < 0 {
		return nil, listening.ErrInvalid
	}
	return overview.Listeners[i].Players, nil
}
