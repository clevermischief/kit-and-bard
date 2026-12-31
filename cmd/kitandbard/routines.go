package main

import (
	"context"
	"crypto/rand"
	"errors"
	"kitandbard/internal/commandlog"
	"time"

	"kitandbard/internal/apikey"
	"kitandbard/internal/library"
	"kitandbard/internal/listeners"
	"kitandbard/internal/notify"
	"kitandbard/internal/players"
	"kitandbard/internal/routinerun"
	"kitandbard/internal/server"
	"kitandbard/internal/streams"
	"kitandbard/internal/vault"
	"kitandbard/internal/vault/credential"
)

// parentNoticeTimeout bounds how long a dashboard command waits to tell routines about it.
const parentNoticeTimeout = 2 * time.Second

// newRoutines builds the routine runner and the service the routes use. The pool is
// bound late, as for stream limits; schedules use the household timezone, which is the
// server's (TZ in a container) until the household chooses one.
func newRoutines(ctx context.Context, opts runtimeOptions, commands commandlog.Commander, events *server.PlayerEvents, playing *streamPlaying) (*routinerun.Runner, error) {
	runner, err := routinerun.New(routinerun.Options{Store: opts.players.routines, Library: opts.accounts.Inspector,
		Commands: commands.Command,
		Now:      time.Now, Location: opts.zone.Location, Logger: opts.logger, Publish: func(event routinerun.RoutineEvent) { events.PublishRoutine(event) },
		Streams: routineStreams(opts.streams, opts.notifications), Stream: playing.on})
	if err != nil {
		return nil, err
	}
	playing.poke.Store(new(runner.Poke))
	service, err := routinerun.NewService(routinerun.ServiceOptions{Definitions: opts.players.routines, Runs: opts.players.routines, Runner: runner,
		Cards: libraryCards(opts.collection), Players: knownPlayers(opts.players.players), Now: time.Now, Location: opts.zone.Location})
	if err != nil {
		return nil, err
	}
	opts.accounts.ParentCommand, opts.accounts.Routines = parentNotice(runner), service
	// Listener profiles, favourites and ratings check the same library and players.
	household, err := listeners.New(listeners.Options{Store: opts.players.listeners, Cards: listeners.Lookup(libraryCards(opts.collection)),
		Players: listeners.Lookup(knownPlayers(opts.players.players)), Heard: opts.players.heard})
	if err != nil {
		return nil, err
	}
	opts.accounts.Listeners, opts.accounts.Heard = household, household
	keys, err := newKeys(ctx, opts)
	if err != nil {
		return nil, err
	}
	opts.accounts.Keys = keys
	return runner, nil
}

// newKeys builds API keys, which check the same players and library. Link
// secrets are sealed with the master key, so Settings can show each address again.
func newKeys(ctx context.Context, opts runtimeOptions) (*apikey.Service, error) {
	key, err := vault.LoadKey(ctx, opts.keyPath, false, rand.Reader)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	aead, err := credential.NewCipher(key)
	if err != nil {
		return nil, err
	}
	sealer, err := apikey.NewCipherSealer(aead, opts.accounts.Random)
	if err != nil {
		return nil, err
	}
	return apikey.New(apikey.Options{Store: opts.players.keys, Players: apikey.Lookup(knownPlayers(opts.players.players)),
		Cards: apikey.Lookup(libraryCards(opts.collection)), Random: opts.accounts.Random, Now: time.Now, Sealer: sealer})
}

// libraryCards looks up the household library a routine may play from.
func libraryCards(collection *library.Service) routinerun.Lookup {
	return func(ctx context.Context) (func(string) bool, error) {
		if collection == nil {
			return nil, errors.New("library unavailable")
		}
		snapshot, err := collection.Current(ctx)
		if err != nil {
			return nil, err
		}
		ids := make(map[string]bool, len(snapshot.Cards))
		for _, card := range snapshot.Cards {
			ids[card.ID] = true
		}
		return func(id string) bool { return ids[id] }, nil
	}
}

// knownPlayers looks up the saved players, hidden ones included.
func knownPlayers(repository players.Repository) routinerun.Lookup {
	return func(ctx context.Context) (func(string) bool, error) {
		collection, err := repository.LoadPlayers(ctx)
		if err != nil {
			return nil, err
		}
		ids := make(map[string]bool, len(collection.Players))
		for _, player := range collection.Players {
			ids[player.ID] = true
		}
		return func(id string) bool { return ids[id] }, nil
	}
}

// routineStreams checks a stream card as a routine starts it and alerts the channels that
// chose it when the stream does not answer. No alerts, no check.
func routineStreams(cards streams.Cards, alerts *notify.Service) *routinerun.StreamCheck {
	if alerts == nil || cards.Service == nil {
		return nil
	}
	return &routinerun.StreamCheck{Down: alerts.StreamDown,
		Check: func(ctx context.Context, card, chapter, track string) (bool, error) {
			status, err := cards.Check(ctx, card, chapter, track, false)
			return status.Status != "down", err
		}}
}

func parentNotice(runner *routinerun.Runner) server.ParentCommandHook {
	return func(ctx context.Context, id, action string) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), parentNoticeTimeout)
		defer cancel()
		runner.Parent(ctx, id, action)
	}
}
