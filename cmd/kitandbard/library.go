package main

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"time"

	"kitandbard/internal/artwork"
	"kitandbard/internal/library"
	"kitandbard/internal/notify"
	"kitandbard/internal/server"
	"kitandbard/internal/storage"
	"kitandbard/internal/streams"
	"kitandbard/internal/yoto"
	"kitandbard/internal/zone"
)

type runtimeOptions struct {
	accounts      *server.AccountOptions
	controls      *yoto.Controls
	library       libraryStores
	players       playerStores
	logger        *slog.Logger
	dataDir       string
	keyPath       string
	publicURL     string // https enables Web Push
	historyDays   int
	notifications *notify.Service
	zone          *zone.Zone
	serverZone    *time.Location
	collection    *library.Service
	streams       streams.Cards // the server's stream checks, also used by routines
	images        *artwork.Cache
	studio        *storage.Store // studio.db, for listening reports; nil without the Studio module
}

// newArtwork is the household artwork cache, shared by Library and the Studio card library:
// covers and icons are fetched once and served from this server.
func newArtwork(ctx context.Context, controls *yoto.Controls, dataDir string) (*artwork.Cache, error) {
	client, err := controls.Client("default")
	if err != nil {
		return nil, err
	}
	return artwork.New(ctx, artwork.Options{Root: filepath.Join(dataDir, "artwork"), Limit: 512 << 20, Now: time.Now, KeepURL: yoto.IsIconImageURL,
		Fetch: func(ctx context.Context, raw string) ([]byte, error) { return yoto.FetchArtwork(ctx, client, raw) }})
}

func newRuntime(ctx context.Context, opts runtimeOptions) (playerRuntime, *server.PlayerEvents, error) {
	// The household timezone, for routine schedules, battery reminders and quiet hours.
	server := opts.serverZone
	if server == nil {
		server = time.Local
	}
	household, err := zone.New(ctx, opts.players.alerts, server)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	opts.zone, opts.accounts.Zone = household, household
	alerts, err := newNotifications(ctx, opts)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	opts.notifications, opts.accounts.Notifications = alerts, alerts
	diagnostics, err := newDiagnostics(ctx, opts)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	opts.accounts.Diagnostics = diagnostics
	collection, err := newLibrary(opts.accounts, opts.controls, opts.library, opts.images)
	if err != nil {
		return playerRuntime{}, nil, err
	}
	if _, err := collection.Current(ctx); err != nil {
		return playerRuntime{}, nil, err
	}
	opts.accounts.Library = collection
	opts.accounts.Photos = opts.library.photos
	opts.accounts.Relationships = opts.library.relationships
	opts.accounts.Inspector, opts.collection = collection, collection
	// Self-hosted: home-network streams may be checked from the server.
	opts.streams = streams.Cards{Service: streams.New(streams.Options{Client: streams.NewImportClient(), Now: time.Now}), Sources: collection.Sources}
	opts.accounts.Streams = opts.streams
	runtime, events, err := newPlayers(ctx, opts)
	runtime.library = collection
	runtime.diagnostics = diagnostics
	runtime.notifications = alerts
	return runtime, events, err
}

func newLibrary(accounts *server.AccountOptions, controls *yoto.Controls, stores libraryStores, images *artwork.Cache) (*library.Service, error) {
	api, err := controls.API("default", yoto.APIBase)
	if err != nil {
		return nil, err
	}
	var coverCache library.Artwork
	if images != nil {
		coverCache = images
	}
	var afterSync func()
	if accounts.Builder != nil {
		afterSync = func() { accounts.Builder.RefreshIndex(true) }
	}
	return library.New(library.Options{AfterSync: afterSync, Repository: stores.cards, AccountVersion: accounts.Vault.AuthorizationVersion, Now: time.Now,
		Quarantine: stores.quarantine, Embargo: stores.embargo, Annotations: stores.annotations, LoadContents: stores.metadata.LoadLibraryContents, LoadDetail: stores.metadata.CachedCardDetail, SaveDetail: stores.metadata.SaveCardDetail, Artwork: coverCache,
		Ready: func(ctx context.Context) bool {
			state, err := accounts.Vault.Inspect(ctx)
			return err == nil && (state == "ok" || state == "refreshing")
		},
		FetchDetail: func(ctx context.Context, id string) (yoto.CardDetail, error) {
			return fetchLibraryDetail(ctx, accounts, api, id)
		},
		Fetch: func(ctx context.Context) ([]yoto.LibraryCard, error) {
			authorization := accounts.Vault.AuthorizationVersion()
			token, err := accounts.Vault.Access(ctx, time.Now())
			if err != nil {
				return nil, err
			}
			cards, err := api.Library(ctx, token.AccessToken)
			if errors.Is(err, yoto.ErrSignInRequired) {
				cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer cancel()
				return nil, errors.Join(err, accounts.Vault.RejectAccess(cleanup, token.AccessToken, authorization))
			}
			return cards, err
		},
	})
}

func fetchLibraryDetail(ctx context.Context, accounts *server.AccountOptions, api yoto.API, id string) (yoto.CardDetail, error) {
	authorization := accounts.Vault.AuthorizationVersion()
	token, err := accounts.Vault.Access(ctx, time.Now())
	if err != nil {
		return yoto.CardDetail{}, err
	}
	detail, err := api.CardDetail(ctx, token.AccessToken, id)
	if errors.Is(err, yoto.ErrSignInRequired) {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return yoto.CardDetail{}, errors.Join(err, accounts.Vault.RejectAccess(cleanup, token.AccessToken, authorization))
	}
	return detail, err
}
