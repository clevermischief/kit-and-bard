package main

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/daynight"
	"kitandbard/internal/hardware"
	"kitandbard/internal/players"
	"kitandbard/internal/server"
	"kitandbard/internal/yoto"
)

// newHardware also binds the day and night cache: it hears every config the service
// reads or writes, and reads through the service, held in settings once built.
func newHardware(opts runtimeOptions, players *players.Service, epoch string, dayNight *daynight.Cache, settings *atomic.Pointer[hardware.Service]) (*hardware.Service, error) {
	api, err := opts.controls.API("default", yoto.APIBase)
	if err != nil {
		return nil, err
	}
	observed := func(id string, v hardware.HardwareView) { dayNight.Saved(id, scheduleOf(v)) }
	service, err := hardware.New(hardware.Options{Epoch: epoch, Now: time.Now, Allowed: players.SettingsAllowed, AccountVersion: opts.accounts.Vault.AuthorizationVersion, Observed: observed,
		Read: func(ctx context.Context, id string) (cfg yoto.DeviceConfig, err error) {
			err = hardwareAccess(ctx, opts.accounts, opts.accounts.Vault.AuthorizationVersion(), func(ctx context.Context, token string) error { cfg, err = api.DeviceConfig(ctx, token, id); return err })
			return cfg, err
		},
		Write: func(ctx context.Context, id string, cfg yoto.DeviceConfig, version uint64, guard func() bool) error {
			return hardwareAccess(ctx, opts.accounts, version, func(ctx context.Context, token string) error {
				if !players.SettingsAllowed(id) || !guard() {
					return hardware.ErrUnavailable
				}
				return api.PutDeviceConfig(ctx, token, id, cfg)
			})
		},
		Snapshot: func(ctx context.Context, id string, now time.Time, cfg yoto.DeviceConfig) error {
			return hardware.SaveSnapshot(ctx, filepath.Join(opts.dataDir, "config-snapshots"), id, now, cfg)
		},
		ReadUndo: func(ctx context.Context, id string) (hardware.UndoRecord, error) {
			return hardware.ReadUndoRecord(ctx, filepath.Join(opts.dataDir, "config-snapshots"), id)
		},
		SaveUndo: func(ctx context.Context, id string, record hardware.UndoRecord) error {
			return hardware.SaveUndoRecord(ctx, filepath.Join(opts.dataDir, "config-snapshots"), id, record)
		},
	})
	if err == nil {
		settings.Store(service)
	}
	return service, err
}

func hardwareAccess(ctx context.Context, accounts *server.AccountOptions, version uint64, operation func(context.Context, string) error) error {
	if version != accounts.Vault.AuthorizationVersion() {
		return hardware.ErrUnavailable
	}
	token, err := accounts.Vault.Access(ctx, time.Now())
	if err != nil {
		return err
	}
	if version != accounts.Vault.AuthorizationVersion() {
		return hardware.ErrUnavailable
	}
	err = operation(ctx, token.AccessToken)
	if errors.Is(err, yoto.ErrSignInRequired) {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return errors.Join(err, accounts.Vault.RejectAccess(cleanup, token.AccessToken, version))
	}
	return err
}

// newDayNight keeps each player's day and night settings for the tiles. It reads them
// through the hardware service, bound late because that service is built after the publisher.
func newDayNight(logger *slog.Logger, settings *atomic.Pointer[hardware.Service], changed func()) (*daynight.Cache, error) {
	return daynight.New(daynight.Options{Now: time.Now, Logger: logger, Changed: changed,
		Read: func(ctx context.Context, id string) (daynight.Schedule, error) {
			service := settings.Load()
			if service == nil {
				return daynight.Schedule{}, hardware.ErrUnavailable
			}
			view, err := service.Peek(ctx, id)
			return scheduleOf(view), err
		}})
}

// recheckingCommands sends player commands and, after a Check player request went out, has the
// day and night cache read that player's config again: a limit changed in the official app
// otherwise waits for the cache's own schedule.
type recheckingCommands struct {
	commands server.PlayerCommander
	dayNight *daynight.Cache
}

func (r recheckingCommands) Command(ctx context.Context, id string, request actor.ControlRequest) error {
	err := r.commands.Command(ctx, id, request)
	if err == nil && request.Action == "refresh" && r.dayNight != nil {
		r.dayNight.Recheck(id)
	}
	return err
}

func scheduleOf(v hardware.HardwareView) daynight.Schedule {
	return daynight.Schedule{DayMax: v.DayMax, NightMax: v.NightMax, DayStarts: v.DayStarts, NightStarts: v.NightStarts,
		HeadphoneVolumeLimited: v.HeadphoneVolumeLimited}
}
