package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"kitandbard/internal/instancelock"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
)

func dispatch(logger *slog.Logger, getenv func(string) string, args []string) error {
	if len(args) == 1 && args[0] == "--version" {
		_, err := fmt.Fprintln(os.Stdout, buildVersion())
		return err
	}
	if len(args) == 0 {
		return run(logger, getenv)
	}
	return dispatchOffline(logger, getenv, args)
}

func dispatchOffline(logger *slog.Logger, getenv func(string) string, args []string) error {
	ctx, stop := signalContext()
	defer stop()
	if len(args) == 1 && args[0] == "healthcheck" {
		return checkHealth(ctx, "http://127.0.0.1:8080/readyz")
	}
	if len(args) == 2 && args[0] == "admin" && args[1] == "reset-password" {
		info, err := os.Stdin.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice != 0 {
			return errors.New("supply the new password on standard input through a pipe")
		}
		cancelRead := context.AfterFunc(ctx, func() { _ = os.Stdin.Close() })
		defer cancelRead()
		return resetPassword(ctx, getenv, os.Stdin)
	}
	if len(args) == 2 && args[0] == "storage" && args[1] == "sanitize-copy" {
		return sanitizeCopy(ctx, getenv)
	}
	if args[0] == "storage" {
		return offlineCommand(ctx, args[1:], os.Stderr, logger)
	}
	if args[0] == "reset-data" {
		return offlineResetData(ctx, getenv, args[1:], os.Stderr, logger)
	}
	return errors.New("usage: kitandbard [--version | healthcheck | admin reset-password | reset-data --help | storage <prepare|activate|verify|restore|sanitize-copy> --help]")
}

func offlineResetData(ctx context.Context, getenv func(string) string, args []string, output io.Writer, logger *slog.Logger) error {
	flags := flag.NewFlagSet("reset-data", flag.ContinueOnError)
	flags.SetOutput(output)
	dataDir := getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "data"
	}
	mediaDir := getenv("STUDIO_MEDIA_DIR")
	var confirm string
	flags.StringVar(&dataDir, "data-dir", dataDir, "path to the Kit & Bard data directory")
	flags.StringVar(&mediaDir, "studio-media-dir", mediaDir, "optional custom Studio media directory")
	flags.StringVar(&confirm, "confirm", "", "exact confirmation phrase: "+storage.ResetConfirmPhrase)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if confirm != storage.ResetConfirmPhrase {
		return errors.New("pass --confirm \"" + storage.ResetConfirmPhrase + "\" to confirm Yoto-data reset")
	}
	if mediaDir == "" {
		mediaDir = filepath.Join(dataDir, "studio-media")
	}
	held, err := instancelock.Acquire(ctx, dataDir)
	if err != nil {
		return err
	}
	defer func() {
		if err := held.Close(); err != nil {
			logger.ErrorContext(ctx, "release instance ownership", "err", err)
		}
	}()
	if err := storage.ValidateResetMedia(ctx, dataDir, mediaDir); err != nil {
		return err
	}
	if err := storage.WriteResetPending(ctx, dataDir, time.Now()); err != nil {
		return err
	}
	if _, err := storage.FinishPendingReset(ctx, dataDir, mediaDir); err != nil {
		return err
	}
	logger.InfoContext(ctx, "Yoto-data reset complete; local accounts and master key preserved")
	return nil
}

type offlineOptions struct {
	action      string
	dataDir     string
	key         string
	recoveryDir string
	destination string
	offline     bool
}

func offlineCommand(ctx context.Context, args []string, output io.Writer, logger *slog.Logger) error {
	opts, err := parseOffline(args, output)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	// Probe platform support before creating directories, lock files or snapshots.
	if runtime.GOOS != "linux" {
		return storage.ErrRecoveryDurability
	}
	if opts.action == "verify" || opts.action == "restore" {
		return offlineRecovery(ctx, opts, logger)
	}
	return offlineCutover(ctx, opts, logger)
}

func offlineRecovery(ctx context.Context, opts offlineOptions, logger *slog.Logger) error {
	if opts.action == "verify" {
		if _, err := storage.VerifyRecoverySet(ctx, opts.recoveryDir); err != nil {
			return err
		}
		logger.InfoContext(ctx, "recovery set verified")
		return nil
	}
	if err := storage.RestoreRecoverySet(ctx, opts.recoveryDir, opts.destination); err != nil {
		return err
	}
	logger.InfoContext(ctx, "recovery set restored; fresh provider sign-in required")
	return nil
}

func offlineCutover(ctx context.Context, opts offlineOptions, logger *slog.Logger) error {
	if info, err := os.Stat(opts.dataDir); err != nil || !info.IsDir() {
		return errors.New("offline cutover requires an existing data directory")
	}
	held, err := instancelock.Acquire(ctx, opts.dataDir)
	if err != nil {
		return err
	}
	defer func() {
		if err := held.Close(); err != nil {
			logger.ErrorContext(ctx, "release instance ownership", "err", err)
		}
	}()
	request := storage.CutoverRequest{DataDir: opts.dataDir, MasterKeyFile: opts.key}
	if opts.action == "prepare" {
		set, err := storage.PrepareRecoverySet(ctx, request)
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "cutover prepared; recovery set verified; runtime remains blocked", "files", len(set.Files))
		return nil
	}
	if _, err := storage.ActivateRecoverableStores(ctx, request); err != nil {
		return err
	}
	logger.InfoContext(ctx, "owner stores activated; start the server with the retained master key")
	return nil
}

func parseOffline(args []string, output io.Writer) (offlineOptions, error) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintln(output, "usage: kitandbard storage <prepare|activate|verify|restore|sanitize-copy> --help")
		return offlineOptions{}, errors.Join(flag.ErrHelp, err)
	}
	opts := offlineOptions{action: args[0]}
	flags := flag.NewFlagSet("storage "+opts.action, flag.ContinueOnError)
	flags.SetOutput(output)
	switch opts.action {
	case "prepare", "activate":
		flags.StringVar(&opts.dataDir, "data-dir", "", "existing offline installation")
		flags.StringVar(&opts.key, "master-key", "", "existing 32-byte key (default: data-dir/master.key)")
		flags.BoolVar(&opts.offline, "offline", false, "acknowledge all older server binaries are stopped; new binaries enforce an OS lock")
	case "verify", "restore":
		flags.StringVar(&opts.recoveryDir, "recovery-dir", "", "private pinned recovery-set directory")
		if opts.action == "restore" {
			flags.StringVar(&opts.destination, "destination", "", "new data directory; must not exist")
		}
	default:
		return offlineOptions{}, errors.New("unknown storage operation")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return offlineOptions{}, err
	}
	if flags.NArg() != 0 {
		return offlineOptions{}, errors.New("unexpected storage arguments")
	}
	return validateOfflineOptions(opts)
}

func validateOfflineOptions(opts offlineOptions) (offlineOptions, error) {
	if opts.action == "prepare" || opts.action == "activate" {
		if opts.dataDir == "" || !opts.offline {
			return offlineOptions{}, errors.New("explicit --data-dir and --offline are required; stop every older server before proceeding")
		}
		if opts.key == "" {
			opts.key = filepath.Join(opts.dataDir, "master.key")
		}
	} else if opts.recoveryDir == "" || (opts.action == "restore" && opts.destination == "") {
		return offlineOptions{}, errors.New("explicit --recovery-dir and, for restore, --destination are required")
	}
	return opts, nil
}

// Require an explicit restore destination, never the default working instance.
func sanitizeCopy(ctx context.Context, getenv func(string) string) error {
	dir := getenv("DATA_DIR")
	if dir == "" {
		return errors.New("set DATA_DIR to the stopped restore copy")
	}
	enabled, err := modules.Parse(getenv("APP_MODULES"))
	if err != nil {
		return err
	}
	held, err := instancelock.Acquire(ctx, dir)
	if err != nil {
		return err
	}
	defer func() { _ = held.Close() }()
	return storage.SanitizeCopy(ctx, dir, enabled)
}
