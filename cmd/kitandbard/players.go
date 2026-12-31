package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"kitandbard/internal/commandlog"
	"sync/atomic"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/hardware"
	"kitandbard/internal/history"
	"kitandbard/internal/library"
	"kitandbard/internal/players"
	"kitandbard/internal/routinerun"
	"kitandbard/internal/server"
	"kitandbard/internal/streamwatch"
	"kitandbard/internal/yoto"
)

func newPlayers(ctx context.Context, opts runtimeOptions) (playerRuntime, *server.PlayerEvents, error) {
	accounts, controls, stores, logger := opts.accounts, opts.controls, opts.players, opts.logger
	instance, err := newInstanceID()
	if err != nil {
		return playerRuntime{}, nil, err
	}
	collector, err := history.New(ctx, stores.history, instance, logger, history.Options{Now: time.Now, RetentionDays: opts.historyDays, RetentionStore: stores.retention})
	if err != nil {
		return playerRuntime{}, nil, err
	}
	accounts.History, accounts.HistorySettings, accounts.Shortcuts, accounts.Bookmarks = stores.historyRead, collector, stores.shortcuts, stores.bookmarks
	batteryLog, err := newBattery(ctx, opts, instance, collector)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	positions := bookmarks.NewCollector(stores.positions, logger, instance)
	events, err := server.NewPlayerEvents(instance)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	api, err := controls.API("default", yoto.APIBase)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	var commands atomic.Pointer[actor.Pool]
	var names atomic.Pointer[players.Service]
	if accounts.CommandLog, err = newCommandLog(stores.commands, &names); err != nil {
		return playerRuntime{}, nil, err
	}
	watchers, err := newStreamWatchers(ctx, opts, loggedPool(&commands, accounts.CommandLog))
	if err != nil {
		return playerRuntime{}, nil, err
	}
	playing := &streamPlaying{}
	runner, err := newRoutines(ctx, opts, loggedPool(&commands, accounts.CommandLog), events, playing)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	reports := newListeningReports(opts, stores.historyRead)
	totals, err := newListening(ctx, opts, collector)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	publisher, settings, err := newPublisher(opts, events, watchers, loggedPool(&commands, accounts.CommandLog), sessionNews{places: collector, pool: &commands, playing: playing})
	if err != nil {
		return playerRuntime{}, nil, err
	}
	titles, err := newCardTitles(ctx, cardTitleOptions{accounts, api, stores.titles, logger, events, watchers, opts.notifications, publisher})
	if err != nil {
		return playerRuntime{}, nil, err
	}
	persistence, err := players.New(ctx, players.Options{Repository: stores.players, Logger: logger, Publish: titles.Update, RecordingChanged: func(records []players.Record) { collector.SetRecording(records); batteryLog.SetRecording(records) }})
	if err != nil {
		return playerRuntime{}, nil, err
	}
	names.Store(persistence)
	accounts.Hardware, err = newHardware(opts, persistence, instance, publisher.dayNight, settings)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	pool, err := actor.NewPool(actor.PoolOptions{
		Account:        accounts.Vault.Inspect,
		PlaySent:       collector.RecordPlaySend,
		AccountVersion: accounts.Vault.AuthorizationVersion,
		CommandEpoch:   instance,
		AllowControl:   persistence.ControlAllowed,
		AllowStart: func(selection yoto.CardSelection) bool {
			return accounts.Inspector != nil && accounts.Inspector.AllowStart(selection)
		},
		Discover: func(ctx context.Context) ([]actor.Identity, error) { return discoverPlayers(ctx, accounts, api) },
		Dial: func(ctx context.Context, player actor.Identity, delivery actor.Delivery) (actor.Connection, error) {
			return dialHouseholdPlayer(ctx, accounts, player, instance, delivery)
		},
		Publish: fanOut(opts.collection, runner, batteryLog, positions, collector, persistence, reports),
		Now:     time.Now, Wait: waitOutbound, Jitter: outboundJitter, Logger: logger, Watching: events.Watching,
	})
	commands.Store(pool)
	return playerRuntime{pool: pool, persistence: persistence, titles: titles, history: collector, bookmarks: positions, battery: batteryLog, routines: runner, dayNight: publisher.dayNight, sessions: publisher.sessions, reports: reports, totals: totals}, events, err
}

// snapshotFollower is each part that follows the players' reports as they arrive, in order.
type snapshotFollower interface {
	Update(status string, snapshots []actor.Snapshot)
}

// fanOut hands each report of the players to the library's gift plays, every follower in
// order, then the routines.
func fanOut(gifts *library.Service, runner *routinerun.Runner, followers ...snapshotFollower) func(string, []actor.Snapshot) {
	return func(status string, snapshots []actor.Snapshot) {
		if status == "ready" {
			gifts.ObserveGiftPlays(snapshots)
		}
		for _, follower := range followers {
			follower.Update(status, snapshots)
		}
		runner.Observe(snapshots)
	}
}

func dialHouseholdPlayer(ctx context.Context, accounts *server.AccountOptions, player actor.Identity, instance string, delivery actor.Delivery) (actor.Connection, error) {
	// Access serializes refreshes and only returns a durably committed token.
	token, err := accounts.Vault.Access(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	return yoto.DialPlayer(ctx, yoto.PlayerConnConfig{
		Broker: yoto.BrokerURL, DeviceID: player.ID, ClientID: "KBD" + instance[:12] + player.ID,
		Managed: true, Topics: []yoto.Topic{yoto.TopicStatus, yoto.TopicEvents, yoto.TopicResponse},
		Token: func() (string, error) { return token.AccessToken, nil }, OnPacket: delivery.Packet,
		OnLost: func(error) { delivery.Lost() },
	})
}

func newInstanceID() (string, error) {
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(random[:]), nil
}

// newPublisher builds the player list publisher and its day and night cache. The cache
// reads through the hardware service, which is built later and stored in the returned pointer.
// It also starts following what connected services play on the players, which sends
// its own commands, and hands each reading to Activity.
func newPublisher(opts runtimeOptions, events *server.PlayerEvents, watchers []streamWatcher, commands commandlog.Commander, news sessionNews) (*fleetPublisher, *atomic.Pointer[hardware.Service], error) {
	publisher := &fleetPublisher{events: events, images: opts.accounts.Artwork, watchers: watchers, alerts: opts.notifications, library: opts.collection}
	settings := &atomic.Pointer[hardware.Service]{}
	dayNight, err := newDayNight(opts.logger, settings, publisher.republish)
	if err != nil {
		return nil, nil, err
	}
	publisher.dayNight = dayNight
	return publisher, settings, addSessionWatcher(opts, publisher, commands, news)
}

// newStreamWatchers builds stream limits and play records. The pool is bound late: it
// is built after the publisher that feeds these watchers.
func newStreamWatchers(ctx context.Context, opts runtimeOptions, commands commandlog.Commander) ([]streamWatcher, error) {
	limits, err := streamwatch.NewLimits(ctx, streamwatch.LimitOptions{Repository: opts.players.diagnostics, Now: time.Now,
		Commands: func(ctx context.Context, id string, request actor.ControlRequest) error {
			// The stream time limit is Kit & Bard's own, a rule the parent switched on.
			return commands.Command(commandlog.WithSource(ctx, commandlog.CommandSource{Kind: commandlog.KindSystem, Via: "stream_limit"}), id, request)
		}})
	if err != nil {
		return nil, err
	}
	plays, err := streamwatch.NewPlays(ctx, streamwatch.PlayOptions{Repository: opts.players.diagnostics, Now: time.Now, Logger: opts.logger})
	if err != nil {
		return nil, err
	}
	opts.accounts.StreamLimits, opts.accounts.StreamPlays = limits, plays
	return []streamWatcher{limits, plays}, nil
}

func discoverPlayers(ctx context.Context, accounts *server.AccountOptions, api yoto.API) ([]actor.Identity, error) {
	token, err := accounts.Vault.Access(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	devices, err := api.Devices(ctx, token.AccessToken)
	if err != nil {
		return nil, err
	}
	result := make([]actor.Identity, 0, len(devices))
	for _, device := range devices {
		result = append(result, actor.Identity{ID: device.DeviceID, Name: device.Name, Model: device.DeviceType})
	}
	return result, nil
}

// loggedPool sends through the pool once it is running and records every command.
func loggedPool(commands *atomic.Pointer[actor.Pool], log *commandlog.Log) commandlog.Commander {
	return commandlog.Commander{Log: log, Next: func(ctx context.Context, id string, request actor.ControlRequest) error {
		pool := commands.Load()
		if pool == nil {
			return actor.ErrControlUnavailable
		}
		return pool.Command(ctx, id, request)
	}}
}

// newCommandLog keeps every command with its source. Player names come from the
// players service, which is built later.
func newCommandLog(store commandlog.Store, names *atomic.Pointer[players.Service]) (*commandlog.Log, error) {
	return commandlog.New(store, time.Now, func(id string) string {
		if p := names.Load(); p != nil {
			return p.DisplayName(id)
		}
		return ""
	})
}
