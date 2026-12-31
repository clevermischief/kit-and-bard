package main

import (
	"context"
	"io/fs"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"kitandbard/internal/artwork"
	"kitandbard/internal/audiocut"
	"kitandbard/internal/checkin"
	"kitandbard/internal/commandlog"
	"kitandbard/internal/hardware"
	"kitandbard/internal/health"
	"kitandbard/internal/listenreport"
	"kitandbard/internal/media"
	"kitandbard/internal/reviewvideo"
	"kitandbard/internal/server"
	"kitandbard/internal/storage"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

type featureComposition struct {
	reviewArt *artwork.Cache
	accounts  *server.AccountOptions
	players   playerRuntime
	events    *server.PlayerEvents
	outbound  *yoto.Controls
	builder   *studio.Service
	health    *health.Service
	checkin   *checkin.Service
}

// Both services start only once composition completes, after Players is constructed.
func (f *featureComposition) libraryRefresh(enabled bool) func(context.Context, []string) error {
	if !enabled {
		return nil
	}
	return func(ctx context.Context, ids []string) error { return f.players.library.SyncPublished(ctx, ids) }
}

func (f featureComposition) configureReviewEncoder(ctx context.Context, path string, app fs.FS, logger *slog.Logger) {
	if path == "" {
		return
	}
	worker, err := reviewvideo.New(ctx, path, app, f.reviewArt)
	if err != nil {
		logger.WarnContext(ctx, "home review encoder unavailable")
		return
	}
	f.accounts.ReviewEncoder = worker
}

type compositionOptions struct {
	getenv   func(string) string
	dataDir  string
	logger   *slog.Logger
	shutdown func()
}

func composeFeatures(ctx context.Context, store *storage.Runtime, cfg appConfig, opts compositionOptions) (featureComposition, error) {
	getenv, dataDir, logger := opts.getenv, opts.dataDir, opts.logger
	f := featureComposition{}
	// Both modules sign in to Yoto, so both need the guarded outbound client.
	policy, err := outboundPolicy(getenv)
	if err != nil {
		return f, err
	}
	outbound, err := newOutbound(context.WithoutCancel(ctx), policy, logger)
	if err != nil {
		return f, err
	}
	f.outbound = outbound
	accounts, err := composeAccounts(ctx, store, &cfg, outbound, logger)
	if err != nil {
		f.close(logger)
		return featureComposition{}, err
	}
	f.accounts = accounts
	images, err := newArtwork(ctx, outbound, dataDir)
	if err != nil {
		f.close(logger)
		return featureComposition{}, err
	}
	f.reviewArt = images
	accounts.Artwork = images
	backups, err := newBackup(store, dataDir, cfg, accounts, logger)
	if err != nil {
		f.close(logger)
		return featureComposition{}, err
	}
	accounts.Backup = backups
	if cfg.modules.Studio() {
		if f.builder, err = composeStudio(ctx, store, cfg, accounts, builderDeps{syncLibrary: f.libraryRefresh(cfg.modules.Players()), store: store.Studio, library: store.Library, grant: accounts.StudioVault, controls: outbound, images: images, logger: logger}); err != nil {
			f.close(logger)
			return featureComposition{}, err
		}
	}
	if cfg.modules.Players() {
		f.players, f.events, err = newRuntime(ctx, runtimeOptions{accounts: accounts, controls: f.outbound,
			library: bindLibraryStores(store), players: bindPlayerStores(store), logger: logger, dataDir: dataDir, keyPath: cfg.keyPath, publicURL: cfg.security.PublicURL, historyDays: cfg.historyDays, serverZone: cfg.serverZone,
			images: images, studio: store.Studio})
		if err != nil {
			f.close(logger)
			return featureComposition{}, err
		}
		accounts.Players, accounts.PlayerSettings = f.events, f.players.persistence
		logged := commandlog.Commander{Next: f.players.pool.Command, Log: accounts.CommandLog}
		accounts.Commands = recheckingCommands{commands: logged, dayNight: f.players.dayNight}
		accounts.SettingsAllowed = f.players.persistence.SettingsAllowed
	}
	if cfg.modules.Studio() && !cfg.modules.Players() {
		logger.InfoContext(ctx, "listening reports: unavailable", "missing", "players") // reports follow Activity
	}
	// Both modules show connection notices and opt-in weekly check-in.
	if err := f.composeSystemServices(store, cfg, logger); err != nil {
		f.close(logger)
		return featureComposition{}, err
	}
	accounts.DataPrivacy = makeDataPrivacyOptions(store, images, accounts, cfg, opts)
	return f, nil
}

func (f *featureComposition) composeSystemServices(store *storage.Runtime, cfg appConfig, logger *slog.Logger) error {
	var err error
	if f.health, err = newHealth(*f, logger); err != nil {
		return err
	}
	f.accounts.Health = f.health
	if f.checkin, err = newCheckinService(store, cfg, logger); err != nil {
		return err
	}
	f.accounts.Checkin = f.checkin
	return nil
}

func makeDataPrivacyOptions(store *storage.Runtime, images *artwork.Cache, accounts *server.AccountOptions, cfg appConfig, opts compositionOptions) server.DataPrivacyOptions {
	snapDir := filepath.Join(opts.dataDir, "config-snapshots")
	return server.DataPrivacyOptions{
		Store:           store,
		ClearArtwork:    images.Clear,
		CountSnapshots:  func(c context.Context, id string) (int, error) { return hardware.CountPlayerSnapshots(c, snapDir, id) },
		ForgetSnapshots: func(c context.Context, id string) (int, error) { return hardware.ForgetPlayerSnapshots(c, snapDir, id) },
		HistoryRetention: func(_ context.Context) int {
			if accounts.HistorySettings != nil {
				if days := accounts.HistorySettings.Retention().Days; days > 0 {
					return days
				}
			}
			return cfg.historyDays
		},
		CheckReset:      func(c context.Context) error { return storage.ValidateResetMedia(c, opts.dataDir, cfg.mediaDir) },
		StageReset:      func(c context.Context, now time.Time) error { return storage.WriteResetPending(c, opts.dataDir, now) },
		RequestShutdown: opts.shutdown,
	}
}

func (f featureComposition) hintRestart() {
	if f.events != nil {
		f.events.Close()
	}
}

func (f featureComposition) close(logger *slog.Logger) {
	f.hintRestart()
	if f.outbound != nil {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := f.outbound.Close(ctx); err != nil {
			logger.Error("close outbound controls", "err", err)
		}
	}
}

func (f featureComposition) startWorkers(ctx, persistenceCtx context.Context, workers, writers *sync.WaitGroup) {
	f.players.startWorkers(ctx, persistenceCtx, workers, writers)
	if f.health != nil {
		workers.Go(func() { f.health.Run(ctx) })
	}
	if f.builder != nil {
		workers.Go(func() { f.builder.Run(ctx) })
	}
	if f.checkin != nil {
		workers.Go(func() { f.checkin.Run(ctx) })
	}
}

func (p playerRuntime) startWorkers(ctx, persistenceCtx context.Context, workers, writers *sync.WaitGroup) {
	if p.diagnostics != nil {
		workers.Go(func() { p.diagnostics.Run(ctx) })
	}
	if p.notifications != nil {
		workers.Go(func() { p.notifications.Run(ctx) })
	}
	if p.pool != nil {
		workers.Go(func() { p.pool.Run(ctx) })
	}
	if p.routines != nil {
		workers.Go(func() { _ = p.routines.Run(ctx) }) // Run logs a failed start itself
	}
	if p.titles != nil {
		workers.Go(func() { p.titles.Run(ctx) })
	}
	if p.dayNight != nil {
		workers.Go(func() { p.dayNight.Run(ctx) })
	}
	if p.sessions != nil {
		workers.Go(func() { p.sessions.Run(ctx) })
	}
	if p.reports != nil {
		workers.Go(func() { p.reports.Run(ctx) })
	}
	if p.library != nil {
		workers.Go(func() { p.library.Run(ctx) })
		workers.Go(func() { p.library.RunQuarantine(ctx) })
	}
	if p.persistence != nil {
		writers.Go(func() { p.persistence.Run(persistenceCtx) })
	}
	if p.totals != nil {
		workers.Go(func() { p.totals.Run(ctx) })
	}
	if p.history != nil {
		writers.Go(func() { p.history.Run(persistenceCtx) })
	}
	if p.bookmarks != nil {
		writers.Go(func() { p.bookmarks.Run(persistenceCtx) })
	}
	if p.battery != nil {
		writers.Go(func() { p.battery.Run(persistenceCtx) })
	}
}

// composeStudio gives the accounts the shared library reader, the MYO builder, Studio's
// kept files and the home services a parent connected.
func composeStudio(ctx context.Context, store *storage.Runtime, cfg appConfig, accounts *server.AccountOptions, deps builderDeps) (*studio.Service, error) {
	accounts.Studio = store.Library
	files, err := media.New(media.Options{Dir: cfg.mediaDir, Store: store.Studio, Now: time.Now, Available: cfg.media})
	if err != nil {
		return nil, err
	}
	accounts.Media = files
	if store.Studio != nil {
		if cfg.media { // with Studio files switched off there is nowhere to keep a file to cut
			deps.kept = keptAudio{files}
			// A file fetched from a web address is kept there too.
			deps.keeper, deps.web = keptAudio{files}, newWebFiles()
		}
		connected, err := newConnectedServices(ctx, store.Studio, cfg.keyPath, deps.logger)
		if err != nil {
			return nil, err
		}
		accounts.Services, deps.files, deps.spoolDir, deps.spoolLimit = connected, connected, cfg.spoolDir, cfg.spoolLimit
		// FFmpeg runs as its own program, one at a time; without it only MP3 originals
		// that fit a track are copied.
		deps.ffmpeg = audiocut.NewFFmpeg(ctx, cfg.ffmpegPath, 1)
		accounts.Support.FFmpeg = deps.ffmpeg != nil
		if !accounts.Support.FFmpeg {
			deps.logger.InfoContext(ctx, "studio: no FFmpeg; copying takes only MP3 files that fit a track")
		}
		accounts.Reports = listenreport.Preferences{Store: store.Studio, Now: time.Now}
	}
	builder, err := newBuilder(deps)
	if err != nil {
		return nil, err
	}
	if builder != nil {
		accounts.Builder = builder
	}
	return builder, nil
}
