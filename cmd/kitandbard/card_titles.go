package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/cards"
	"kitandbard/internal/daynight"
	"kitandbard/internal/library"
	"kitandbard/internal/notify"
	"kitandbard/internal/server"
	"kitandbard/internal/sessionwatch"
	"kitandbard/internal/streamwatch"
	"kitandbard/internal/yoto"
)

type cardTitleOptions struct {
	accounts *server.AccountOptions
	api      yoto.API
	store    cards.Repository
	logger   *slog.Logger
	events   *server.PlayerEvents
	watchers []streamWatcher
	alerts   *notify.Service
	publish  *fleetPublisher
}

// streamWatcher observes published players for stream tracks (limits and plays).
type streamWatcher interface {
	Observe(context.Context, []streamwatch.Observation)
}

func newCardTitles(ctx context.Context, opts cardTitleOptions) (*cards.Resolver, error) {
	return cards.New(ctx, cards.Options{
		Repository: opts.store, Now: time.Now, Logger: opts.logger,
		AccountVersion: opts.accounts.Vault.AuthorizationVersion,
		Fetch: func(ctx context.Context, id string) (yoto.CardTitleInfo, error) {
			authorization := opts.accounts.Vault.AuthorizationVersion()
			token, err := opts.accounts.Vault.Access(ctx, time.Now())
			if err != nil {
				return yoto.CardTitleInfo{}, err
			}
			metadata, err := opts.api.CardTitle(ctx, token.AccessToken, id)
			if errors.Is(err, yoto.ErrSignInRequired) {
				cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer cancel()
				if rejectErr := opts.accounts.Vault.RejectAccess(cleanup, token.AccessToken, authorization); rejectErr != nil {
					opts.logger.WarnContext(ctx, "account sign-in state could not be updated")
				}
			}
			return metadata, err
		},
		Publish: opts.publish.publish,
	})
}

// fleetPublisher turns the resolver's fleet into the player list the browsers see. It keeps
// the last fleet so a fresh day and night schedule can be shown without waiting for
// the next player report.
type fleetPublisher struct {
	events   *server.PlayerEvents
	images   server.ArtworkSource
	library  *library.Service
	watchers []streamWatcher
	alerts   *notify.Service
	dayNight *daynight.Cache
	sessions *sessionwatch.Watcher // nil without connected services
	mu       sync.Mutex
	last     *cards.Fleet
}

func (p *fleetPublisher) publish(fleet cards.Fleet) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last = &fleet
	if p.dayNight != nil {
		p.dayNight.Observe(dayNightObservations(fleet.Players))
	}
	views := p.views(fleet)
	observations := make([]streamwatch.Observation, 0, len(fleet.Players))
	for i, snapshot := range fleet.Players {
		observations = append(observations, limitObservation(snapshot, views[i]))
	}
	for _, watcher := range p.watchers {
		watcher.Observe(context.Background(), observations)
	}
	if p.alerts != nil {
		p.alerts.ObservePlayers(playerBatteries(views))
	}
	report := server.PlayerList{Status: fleet.Status, Players: views}
	if fleet.Replace {
		p.events.Replace(report)
	} else {
		p.events.Publish(report)
	}
}

// republish sends the last fleet again with the current schedules. The stream watchers and
// alerts already saw that fleet, so they are not told twice.
func (p *fleetPublisher) republish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last != nil {
		p.events.Publish(server.PlayerList{Status: p.last.Status, Players: p.views(*p.last)})
	}
}

func (p *fleetPublisher) views(fleet cards.Fleet) []server.PlayerView {
	views := make([]server.PlayerView, 0, len(fleet.Players))
	for _, snapshot := range fleet.Players {
		view := server.ProjectPlayer(snapshot, fleet.Titles)
		server.DecoratePlayer(&view, snapshot, fleet.Presentation)
		if p.sessions != nil {
			view.Session = playerSession(p.sessions.Get(snapshot.Player.ID, snapshot.CardID, snapshot.ChapterKey, snapshot.TrackKey))
		}
		if p.library != nil {
			server.MaskPlayerGifts(&view, snapshot, p.library.GiftHidden)
		}
		if p.images != nil {
			view.CoverURL = p.images.CoverURL(view.CoverURL, snapshot.CardVersion)
			view.LastCoverURL = p.images.CoverURL(view.LastCoverURL, snapshot.LastCardVersion)
			slotVersion := ""
			if snapshot.SlotCardID == snapshot.LastCardID {
				slotVersion = snapshot.LastCardVersion
			}
			view.SlotCoverURL = p.images.CoverURL(view.SlotCoverURL, slotVersion)
		}
		if p.dayNight != nil {
			view.DayNight = p.dayNight.Get(snapshot.Player.ID)
			if view.DayNight != nil {
				view.HeadphoneVolumeLimited = view.DayNight.HeadphoneVolumeLimited
			}
		}
		views = append(views, view)
	}
	return views
}

func dayNightObservations(snapshots []actor.Snapshot) []daynight.Observation {
	result := make([]daynight.Observation, 0, len(snapshots))
	for _, s := range snapshots {
		result = append(result, daynight.Observation{PlayerID: s.Player.ID, DayMode: s.DayMode, VolumeMax: s.VolumeMax})
	}
	return result
}

func limitObservation(snapshot actor.Snapshot, view server.PlayerView) streamwatch.Observation {
	observation := streamwatch.Observation{PlayerID: snapshot.Player.ID, CardID: snapshot.CardID, Revision: snapshot.ControlRevision,
		ChapterKey: snapshot.ChapterKey, TrackKey: snapshot.TrackKey,
		Online: view.Connection == "online", Stream: view.Stream, Playing: view.Playback == "playing", SleepActive: view.SleepTimerActive != nil && *view.SleepTimerActive}
	if view.StreamingSince > 0 {
		observation.StreamingSince = time.UnixMilli(view.StreamingSince)
	}
	if view.SleepTimerSeconds != nil {
		observation.SleepSeconds = *view.SleepTimerSeconds
	}
	return observation
}
