package main

import (
	"context"
	"sync/atomic"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/commandlog"
	"kitandbard/internal/history"
	"kitandbard/internal/server"
	"kitandbard/internal/sessionwatch"
)

// addSessionWatcher follows what a connected service is playing on the players. It
// needs the Studio module's connected services and the library of saved cards; without
// either there is nothing to follow and nothing is added. The watcher joins the publisher's
// stream watchers and redraws the player list through it. A service sending a player its
// stream keeps that player's stream playing on its tile through quiet spells.
func addSessionWatcher(opts runtimeOptions, publisher *fleetPublisher, commands commandlog.Commander, news sessionNews) error {
	publisher.watchers = append(publisher.watchers, news.playing)
	connected, ok := opts.accounts.Services.(sessionwatch.Services)
	if !ok || opts.collection == nil {
		return nil
	}
	heard := func(player, card, chapter, track string, playing sessionwatch.Playing) {
		news.places.NotePlace(player, card, chapter, track, placeAt(playing))
		if players := news.pool.Load(); players != nil && !playing.Paused {
			players.StreamHeard(player, card, chapter, track)
		}
	}
	watcher, err := sessionwatch.New(sessionwatch.Options{Services: connected, Library: opts.collection, Changed: func() { publisher.republish(); news.playing.changed() }, Heard: heard, Now: time.Now, Logger: opts.logger,
		Commands: func(ctx context.Context, id string, request actor.ControlRequest) error {
			// Kit & Bard's own: it follows the sound of a stream the household's card started.
			return commands.Command(commandlog.WithSource(ctx, commandlog.CommandSource{Kind: commandlog.KindSystem, Via: "service_session"}), id, request)
		}})
	if err != nil {
		return err
	}
	publisher.sessions, publisher.watchers = watcher, append(publisher.watchers, watcher)
	opts.accounts.SessionControls = watcher
	news.playing.sessions.Store(watcher)
	return nil
}

// sessionNews is who is told what a connected service is playing on a player: Activity
// keeps where the title was, the player's stream is kept playing and routines
// see its chapters end.
type sessionNews struct {
	places  placeRecorder
	pool    *atomic.Pointer[actor.Pool]
	playing *streamPlaying
}

// placeRecorder keeps where a service's title was at the start and end of each play.
type placeRecorder interface {
	NotePlace(player, card, chapter, track string, place history.PlaceAt)
}

// placeAt is a service's reading as Activity keeps it: the clocks as they stood when read.
func placeAt(playing sessionwatch.Playing) history.PlaceAt {
	place := history.PlaceAt{At: playing.Read.UnixMilli(), Part: int64(playing.Part), PartTitle: playing.PartTitle}
	if clock := playing.PartClock; clock != nil {
		position := clock.Position.Milliseconds()
		place.PartPosition, place.PartLength = &position, clock.Length.Milliseconds()
	}
	if clock := playing.ItemClock; clock != nil {
		position := clock.Position.Milliseconds()
		place.Position, place.Length = &position, clock.Length.Milliseconds()
	}
	return place
}

// playerSession is a session as the browser reads it, or nil.
func playerSession(playing *sessionwatch.Playing) *server.PlayerSession {
	if playing == nil {
		return nil
	}
	view := &server.PlayerSession{Listener: playing.Listener, Part: int64(playing.Part), PartTitle: playing.PartTitle, Paused: playing.Paused,
		Rate: playing.Rate, ObservedAt: playing.Read.UnixMilli(), Controls: append([]string{}, playing.Controls...), Rates: append([]float64{}, playing.RateChoices()...)}
	if clock := playing.PartClock; clock != nil {
		position := clock.Position.Milliseconds()
		view.PartPosition, view.PartLength = &position, clock.Length.Milliseconds()
	}
	if clock := playing.ItemClock; clock != nil {
		position := clock.Position.Milliseconds()
		view.ItemPosition, view.ItemLength = &position, clock.Length.Milliseconds()
	}
	return view
}
