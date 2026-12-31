// Command kitandbard is the Kit & Bard server: one binary that serves the PWA and API and
// holds the player connections. All dependencies are wired here.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/battery"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/cards"
	"kitandbard/internal/daynight"
	"kitandbard/internal/diagnostics"
	"kitandbard/internal/history"
	"kitandbard/internal/instancelock"
	"kitandbard/internal/library"
	"kitandbard/internal/listening"
	"kitandbard/internal/listenreport"
	"kitandbard/internal/modules"
	"kitandbard/internal/notify"
	"kitandbard/internal/players"
	"kitandbard/internal/reqid"
	"kitandbard/internal/routinerun"
	"kitandbard/internal/server"
	"kitandbard/internal/sessionwatch"
	"kitandbard/internal/storage"
	"kitandbard/web"
)

// shutdownGrace is the drain window after SIGTERM / SIGINT.
const shutdownGrace = 10 * time.Second

func main() {
	logger := slog.New(reqid.NewHandler(slog.NewJSONHandler(os.Stderr, nil))).With("version", buildVersion())
	if err := dispatch(logger, os.Getenv, os.Args[1:]); err != nil {
		logger.Error("exit", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, getenv func(string) string) error {
	addr := listenAddress(getenv)
	ctx, stop := signalContext()
	defer stop()
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	dataDir := getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	enabled, err := modules.Parse(getenv("APP_MODULES"))
	if err != nil {
		return err
	}
	ownership, err := instancelock.Acquire(runCtx, dataDir)
	if err != nil {
		return err
	}
	defer func() {
		if err := ownership.Close(); err != nil {
			logger.Error("release instance ownership", "err", err)
		}
	}()
	if err := finishStartupReset(runCtx, logger, dataDir, getenv); err != nil {
		return err
	}
	store, err := storage.OpenRuntimeModules(runCtx, dataDir, enabled)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	store.SetLogger(logger)
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := store.Close(closeCtx); err != nil {
			logger.Error("close storage", "err", err)
		}
	}()
	cfg, err := readConfig(runCtx, getenv, dataDir)
	if err != nil {
		return err
	}
	features, err := composeFeatures(runCtx, store, cfg, compositionOptions{getenv: getenv, dataDir: dataDir, logger: logger, shutdown: cancelRun})
	if err != nil {
		return err
	}
	defer features.close(logger)
	app, err := web.App()
	if err != nil {
		return err
	}
	if enabled.Players() {
		features.configureReviewEncoder(runCtx, getenv("REVIEW_CHROME_PATH"), app, logger)
	}
	srv, err := server.New(server.Options{
		Addr:   addr,
		Logger: logger,
		Web:    app,
		Boot: server.Boot{
			Edition:        "community",
			Version:        buildVersion(),
			Modules:        enabled.Names(),
			ModuleVersions: enabled.Versions(),
			SourceURL:      buildSourceURL(),
			License:        appLicense,
		},
		Security: cfg.security,
		Accounts: features.accounts,
	})
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}
	srv.RegisterOnShutdown(features.hintRestart)
	return serve(runCtx, srv, logger, features)
}

type playerRuntime struct {
	diagnostics   *diagnostics.Service
	notifications *notify.Service
	pool          *actor.Pool
	persistence   *players.Service
	titles        *cards.Resolver
	library       *library.Service
	history       *history.Service
	bookmarks     *bookmarks.Collector
	battery       *battery.Service
	routines      *routinerun.Runner
	dayNight      *daynight.Cache
	sessions      *sessionwatch.Watcher
	reports       *listenreport.Reporter
	totals        *listening.Service
}

func serve(ctx context.Context, srv *http.Server, logger *slog.Logger, features featureComposition) error {
	playerCtx, cancelPlayers := context.WithCancel(ctx)
	persistenceCtx, cancelPersistence := context.WithCancel(context.WithoutCancel(ctx))
	var drainDeadline time.Time
	errc := make(chan error, 1)
	var workers sync.WaitGroup
	var writers sync.WaitGroup
	features.startWorkers(playerCtx, persistenceCtx, &workers, &writers)
	workers.Go(func() {
		defer func() {
			if recover() != nil {
				logger.ErrorContext(ctx, "HTTP server panicked", "stack", string(debug.Stack()))
				errc <- errors.New("HTTP server failed")
			}
		}()
		logger.InfoContext(ctx, "listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	})
	defer func() {
		if drainDeadline.IsZero() {
			drainDeadline = time.Now().Add(shutdownGrace)
		}
		drain, stopDrain := context.WithDeadline(context.WithoutCancel(ctx), drainDeadline)
		defer stopDrain()
		cancelPlayers()
		workers.Wait()
		cancelPersistence()
		writers.Wait()
		final, cancel := context.WithTimeout(drain, 5*time.Second)
		defer cancel()
		features.players.flush(final, logger)
	}()

	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	logger.InfoContext(ctx, "shutting down")
	drainDeadline = time.Now().Add(shutdownGrace)
	drain, stopDrain := context.WithDeadline(context.WithoutCancel(ctx), drainDeadline)
	defer stopDrain()
	if err := srv.Shutdown(drain); err != nil {
		_ = srv.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func (p playerRuntime) flush(ctx context.Context, logger *slog.Logger) {
	p.flushBookmarks(ctx, logger)
	p.flushBattery(ctx, logger)
	if p.persistence != nil {
		if err := p.persistence.Flush(ctx); err != nil {
			logger.ErrorContext(ctx, "cannot save final player snapshots")
		}
	}
	if p.history != nil {
		if err := p.history.Flush(ctx); err != nil {
			logger.ErrorContext(ctx, "cannot save final listening history")
		}
	}
}

func (p playerRuntime) flushBookmarks(ctx context.Context, logger *slog.Logger) {
	if p.bookmarks != nil {
		if err := p.bookmarks.Flush(ctx); err != nil {
			logger.ErrorContext(ctx, "cannot save final card positions")
		}
	}
}

func finishStartupReset(ctx context.Context, logger *slog.Logger, dataDir string, getenv func(string) string) error {
	mediaDir := getenv("STUDIO_MEDIA_DIR")
	if mediaDir == "" {
		mediaDir = filepath.Join(dataDir, "studio-media")
	}
	resetDone, err := storage.FinishPendingReset(ctx, dataDir, mediaDir)
	if err != nil {
		return fmt.Errorf("finish pending reset: %w", err)
	}
	if resetDone {
		logger.InfoContext(ctx, "completed pending Yoto-data reset")
	}
	return nil
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func listenAddress(getenv func(string) string) string {
	if addr := getenv("LISTEN_ADDR"); addr != "" {
		return addr
	}
	return "127.0.0.1:8080"
}
